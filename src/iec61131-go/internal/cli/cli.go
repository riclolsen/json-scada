/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package cli holds the engineering subcommands of iec61131-runtime:
// checking a project, moving it between a directory and MongoDB, and
// deploying it.
package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"iec61131-go/internal/drv"
	"iec61131-go/internal/engine"
	"iec61131-go/internal/project"

	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Dispatch runs a subcommand. ok is false when name is not a subcommand
// (then the arguments are the driver's positional ones).
func Dispatch(name string, args []string, stdin io.Reader, stdout, stderr io.Writer) (code int, ok bool) {
	switch name {
	case "check":
		return check(args, stdin, stdout, stderr), true
	case "pull":
		return pull(args, stdout, stderr), true
	case "push":
		return push(args, stdout, stderr), true
	case "deploy":
		return deploy(args, stdout, stderr), true
	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "%s %s (engine nautilus %s)\n", drv.Msg, drv.Version, EngineVersion)
		return 0, true
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usage)
		return 0, true
	}
	return 0, false
}

// EngineVersion is the pinned nautilus version.
const EngineVersion = "v0.23.2"

const usage = `iec61131-runtime [instance] [logLevel] [configFile]     run the driver
iec61131-runtime check  (--dir D | --project P [--working] | --stdin) [--json] [--config F]
iec61131-runtime pull   --project P --dir D [--deployed] [--config F]
iec61131-runtime push   --dir D [--project P] [--deploy] [--comment C] [--user U] [--config F]
iec61131-runtime deploy --project P [--comment C] [--user U] [--config F]
iec61131-runtime version
`

// CheckResult is the JSON output of check.
type CheckResult struct {
	OK          bool                `json:"ok"`
	Project     string              `json:"project"`
	Hash        string              `json:"hash,omitempty"`
	Variables   []CheckVar          `json:"variables"`
	Diagnostics []engine.Diagnostic `json:"diagnostics"`
}

// CheckVar is one global variable of a checked project.
type CheckVar struct {
	Name  string   `json:"name"`
	Type  string   `json:"type"`
	Tasks []string `json:"tasks"`
}

func check(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "", "project directory")
	name := fs.String("project", "", "project name in MongoDB")
	working := fs.Bool("working", false, "check the working version instead of the deployed one")
	fromStdin := fs.Bool("stdin", false, "read the project as JSON from stdin")
	asJSON := fs.Bool("json", false, "JSON output")
	conf := fs.String("config", "", "json-scada.json")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	var p *project.Project
	var err error
	switch {
	case *fromStdin:
		p = &project.Project{}
		dec := json.NewDecoder(io.LimitReader(stdin, project.MaxSourceBytes*2))
		if err = dec.Decode(p); err == nil {
			p.Normalize()
		}
	case *dir != "":
		p, err = project.LoadDir(*dir)
	case *name != "":
		err = withDB(*conf, func(ctx context.Context, db *mongo.Database) error {
			coll := db.Collection(project.ProjectsCollection)
			if *working {
				p, err = project.LoadWorking(ctx, coll, *name)
				return err
			}
			d, err := project.LoadDeployed(ctx, coll, *name)
			if err == nil {
				p = &d.Project
			}
			return err
		})
	default:
		fs.Usage()
		return 2
	}
	if err != nil {
		return report(stdout, *asJSON, CheckResult{Diagnostics: []engine.Diagnostic{{Severity: engine.SevError, Message: err.Error()}}})
	}
	a := engine.Analyze(p)
	res := CheckResult{OK: a.OK(), Project: p.Name, Hash: p.Hash(), Diagnostics: a.Diagnostics, Variables: []CheckVar{}}
	for _, n := range a.VarNames() {
		v, _ := a.Var(n)
		res.Variables = append(res.Variables, CheckVar{Name: v.Name, Type: v.TypeName, Tasks: v.Tasks})
	}
	return report(stdout, *asJSON, res)
}

func report(w io.Writer, asJSON bool, r CheckResult) int {
	if r.Diagnostics == nil {
		r.Diagnostics = []engine.Diagnostic{}
	}
	r.OK = !engine.HasErrors(r.Diagnostics)
	if asJSON {
		b, _ := json.MarshalIndent(r, "", "  ")
		fmt.Fprintln(w, string(b))
	} else {
		for _, d := range r.Diagnostics {
			fmt.Fprintln(w, d.String())
		}
		if r.OK {
			fmt.Fprintf(w, "project %s: OK, %d variables\n", r.Project, len(r.Variables))
		}
	}
	if r.OK {
		return 0
	}
	return 1
}

func pull(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("pull", flag.ContinueOnError)
	fs.SetOutput(stderr)
	name := fs.String("project", "", "project name")
	dir := fs.String("dir", "", "target directory")
	deployed := fs.Bool("deployed", false, "pull the deployed version instead of the working one")
	conf := fs.String("config", "", "json-scada.json")
	if err := fs.Parse(args); err != nil || *name == "" || *dir == "" {
		fmt.Fprint(stderr, "usage: pull --project P --dir D [--deployed]\n")
		return 2
	}
	err := withDB(*conf, func(ctx context.Context, db *mongo.Database) error {
		coll := db.Collection(project.ProjectsCollection)
		var p *project.Project
		if *deployed {
			d, err := project.LoadDeployed(ctx, coll, *name)
			if err != nil {
				return err
			}
			p = &d.Project
		} else {
			var err error
			if p, err = project.LoadWorking(ctx, coll, *name); err != nil {
				return err
			}
		}
		if err := project.SaveDir(p, *dir); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "project %s version %d written to %s\n", p.Name, p.Version, *dir)
		return nil
	})
	return exitOn(stderr, err)
}

func push(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("push", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "", "project directory")
	name := fs.String("project", "", "project name (default: from project.json or the directory)")
	doDeploy := fs.Bool("deploy", false, "deploy the pushed version")
	comment := fs.String("comment", "", "deploy comment")
	user := fs.String("user", defaultUser(), "user recorded as author")
	conf := fs.String("config", "", "json-scada.json")
	if err := fs.Parse(args); err != nil || *dir == "" {
		fmt.Fprint(stderr, "usage: push --dir D [--project P] [--deploy] [--comment C] [--user U]\n")
		return 2
	}
	p, err := project.LoadDir(*dir)
	if err != nil {
		return exitOn(stderr, err)
	}
	if *name != "" {
		p.Name = *name
	}
	a := engine.Analyze(p)
	for _, d := range a.Diagnostics {
		fmt.Fprintln(stderr, d.String())
	}
	if !a.OK() {
		return 1
	}
	err = withDB(*conf, func(ctx context.Context, db *mongo.Database) error {
		if err := project.EnsureIndexes(ctx, db); err != nil {
			return err
		}
		v, err := project.SaveWorking(ctx, db.Collection(project.ProjectsCollection), p, *user)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "project %s saved as version %d\n", p.Name, v)
		if *doDeploy {
			d, err := project.Deploy(ctx, db, p.Name, v, *user, *comment)
			if err != nil {
				return err
			}
			fmt.Fprintf(stdout, "project %s version %d deployed (%s)\n", p.Name, d.Version, d.Hash)
		}
		return nil
	})
	return exitOn(stderr, err)
}

func deploy(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("deploy", flag.ContinueOnError)
	fs.SetOutput(stderr)
	name := fs.String("project", "", "project name")
	comment := fs.String("comment", "", "deploy comment")
	user := fs.String("user", defaultUser(), "user recorded as deployer")
	conf := fs.String("config", "", "json-scada.json")
	if err := fs.Parse(args); err != nil || *name == "" {
		fmt.Fprint(stderr, "usage: deploy --project P [--comment C] [--user U]\n")
		return 2
	}
	err := withDB(*conf, func(ctx context.Context, db *mongo.Database) error {
		p, err := project.LoadWorking(ctx, db.Collection(project.ProjectsCollection), *name)
		if err != nil {
			return err
		}
		a := engine.Analyze(p)
		for _, d := range a.Diagnostics {
			fmt.Fprintln(stderr, d.String())
		}
		if !a.OK() {
			return fmt.Errorf("project %s has errors, not deployed", *name)
		}
		d, err := project.Deploy(ctx, db, *name, p.Version, *user, *comment)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "project %s version %d deployed (%s)\n", d.Name, d.Version, d.Hash)
		return nil
	})
	return exitOn(stderr, err)
}

func withDB(confPath string, fn func(ctx context.Context, db *mongo.Database) error) error {
	path := drv.ConfigPath(confPath)
	cfg, err := drv.LoadConfig(path)
	if err != nil {
		return fmt.Errorf("config %s: %w", path, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cli, db, err := jsmongo.ConnectAndPing(cfg)
	if err != nil {
		return fmt.Errorf("MongoDB: %w", err)
	}
	defer func() { _ = cli.Disconnect(context.Background()) }()
	return fn(ctx, db)
}

func exitOn(stderr io.Writer, err error) int {
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}

func defaultUser() string {
	for _, k := range []string{"USER", "USERNAME"} {
		if u := strings.TrimSpace(os.Getenv(k)); u != "" {
			return "cli:" + u
		}
	}
	return "cli"
}
