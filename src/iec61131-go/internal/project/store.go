/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package project

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Collection names.
const (
	ProjectsCollection = "iec61131Projects"
	HistoryCollection  = "iec61131ProjectHistory"
	RetainCollection   = "iec61131Retain"
)

// ManifestFile is the project description inside a project directory.
const ManifestFile = "project.json"

// ErrNotFound is returned when a project (or its deployed version) does not exist.
var ErrNotFound = errors.New("project not found")

// ErrNotDeployed is returned for a project that exists but was never deployed.
var ErrNotDeployed = errors.New("project has no deployed version")

// Deployed is what a project's "deployed" sub-document holds: a full
// snapshot of the executable project plus who deployed it and when.
type Deployed struct {
	Project `bson:",inline"`
	Hash    string    `bson:"hash"`
	At      time.Time `bson:"at"`
	By      string    `bson:"by"`
	Comment string    `bson:"comment,omitempty"`
}

// ---------------------------------------------------------------- directory

// manifest is project.json: the project without source texts. When Sources
// is empty every file with a known extension in the directory is a source.
type manifest struct {
	Name           string          `json:"name"`
	Description    string          `json:"description,omitempty"`
	MainTask       Task            `json:"mainTask"`
	Tasks          []Task          `json:"tasks,omitempty"`
	Sources        []Source        `json:"sources,omitempty"`
	Inputs         []Input         `json:"inputs,omitempty"`
	State          []StateVar      `json:"state,omitempty"`
	CommandOutputs []CommandOutput `json:"commandOutputs,omitempty"`
	Tags           []TagSpec       `json:"tags,omitempty"`
	Methods        []Method        `json:"methods,omitempty"`
}

// LoadDir reads a project directory: project.json plus its source files.
// The project name defaults to the directory name.
func LoadDir(dir string) (*Project, error) {
	b, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: no %s in %s", ErrNotFound, ManifestFile, dir)
		}
		return nil, err
	}
	var m manifest
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, ManifestFile), err)
	}
	p := &Project{
		Name: m.Name, Description: m.Description, MainTask: m.MainTask, Tasks: m.Tasks,
		Inputs: m.Inputs, State: m.State, CommandOutputs: m.CommandOutputs, Tags: m.Tags, Methods: m.Methods,
	}
	if p.Name == "" {
		p.Name = filepath.Base(filepath.Clean(dir))
	}
	srcs := m.Sources
	if len(srcs) == 0 {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !e.IsDir() && LanguageFromName(e.Name()) != "" {
				srcs = append(srcs, Source{Name: e.Name()})
			}
		}
		sort.Slice(srcs, func(i, j int) bool { return srcs[i].Name < srcs[j].Name })
	}
	for _, s := range srcs {
		if s.Name == "" || strings.ContainsAny(s.Name, `/\`) {
			return nil, fmt.Errorf("invalid source name %q in %s", s.Name, ManifestFile)
		}
		text, err := os.ReadFile(filepath.Join(dir, s.Name))
		if err != nil {
			return nil, err
		}
		s.Text = string(text)
		p.Sources = append(p.Sources, s)
	}
	p.Normalize()
	return p, nil
}

// SaveDir writes a project as project.json plus one file per source. Files
// of sources no longer in the project are left in place.
func SaveDir(p *Project, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	m := manifest{
		Name: p.Name, Description: p.Description, MainTask: p.MainTask, Tasks: p.Tasks,
		Inputs: p.Inputs, State: p.State, CommandOutputs: p.CommandOutputs, Tags: p.Tags, Methods: p.Methods,
	}
	for _, s := range p.Sources {
		if s.Name == "" || strings.ContainsAny(s.Name, `/\`) {
			return fmt.Errorf("invalid source name %q", s.Name)
		}
		m.Sources = append(m.Sources, Source{Name: s.Name, Language: s.Language})
		if err := os.WriteFile(filepath.Join(dir, s.Name), []byte(s.Text), 0o644); err != nil {
			return err
		}
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, ManifestFile), append(b, '\n'), 0o644)
}

// ------------------------------------------------------------------ MongoDB

// LoadDeployed reads the deployed snapshot of a project.
func LoadDeployed(ctx context.Context, coll *mongo.Collection, name string) (*Deployed, error) {
	var doc struct {
		Name     string    `bson:"name"`
		Deployed *Deployed `bson:"deployed"`
	}
	err := coll.FindOne(ctx, bson.M{"name": name}, options.FindOne().SetProjection(bson.M{"name": 1, "deployed": 1})).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, fmt.Errorf("%w: %q", ErrNotFound, name)
	}
	if err != nil {
		return nil, err
	}
	if doc.Deployed == nil || len(doc.Deployed.Sources) == 0 {
		return nil, fmt.Errorf("%w: %q", ErrNotDeployed, name)
	}
	d := doc.Deployed
	d.Name = doc.Name
	d.Normalize()
	return d, nil
}

// DeployedHash reads only the hash of a project's deployed version (the
// cheap poll a runtime does to notice a deploy). "" when not deployed.
func DeployedHash(ctx context.Context, coll *mongo.Collection, name string) (string, error) {
	var doc struct {
		Deployed struct {
			Hash string `bson:"hash"`
		} `bson:"deployed"`
	}
	err := coll.FindOne(ctx, bson.M{"name": name}, options.FindOne().SetProjection(bson.M{"deployed.hash": 1})).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", fmt.Errorf("%w: %q", ErrNotFound, name)
	}
	return doc.Deployed.Hash, err
}

// LoadWorking reads the working (edited, maybe not deployed) version.
func LoadWorking(ctx context.Context, coll *mongo.Collection, name string) (*Project, error) {
	var p Project
	err := coll.FindOne(ctx, bson.M{"name": name}).Decode(&p)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, fmt.Errorf("%w: %q", ErrNotFound, name)
	}
	if err != nil {
		return nil, err
	}
	p.Normalize()
	return &p, nil
}

// SaveWorking stores p as the new working version (version + 1), creating
// the project when needed. It returns the new version number.
func SaveWorking(ctx context.Context, coll *mongo.Collection, p *Project, by string) (int, error) {
	var cur struct {
		Version int `bson:"version"`
	}
	err := coll.FindOne(ctx, bson.M{"name": p.Name}).Decode(&cur)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return 0, err
	}
	v := cur.Version + 1
	_, err = coll.UpdateOne(ctx, bson.M{"name": p.Name}, bson.M{"$set": bson.M{
		"description":    p.Description,
		"version":        v,
		"mainTask":       p.MainTask,
		"tasks":          nonNil(p.Tasks),
		"sources":        nonNil(p.Sources),
		"inputs":         nonNil(p.Inputs),
		"state":          nonNil(p.State),
		"commandOutputs": nonNil(p.CommandOutputs),
		"tags":           nonNil(p.Tags),
		"methods":        nonNil(p.Methods),
		"hash":           p.Hash(),
		"updatedAt":      time.Now(),
		"updatedBy":      by,
	}}, options.UpdateOne().SetUpsert(true))
	return v, err
}

// ErrChanged is returned by Deploy when the working version is no longer
// the one the caller checked.
var ErrChanged = errors.New("project changed since it was checked")

// Deploy makes the working version the deployed one and records it in the
// history collection. version is the working version the caller checked:
// a project saved again since then is not deployed (ErrChanged).
func Deploy(ctx context.Context, db *mongo.Database, name string, version int, by, comment string) (*Deployed, error) {
	coll := db.Collection(ProjectsCollection)
	p, err := LoadWorking(ctx, coll, name)
	if err != nil {
		return nil, err
	}
	if p.Version != version {
		return nil, fmt.Errorf("%w: %q is at version %d, version %d was checked", ErrChanged, name, p.Version, version)
	}
	d := &Deployed{Project: *p, Hash: p.Hash(), At: time.Now(), By: by, Comment: comment}
	hist := db.Collection(HistoryCollection)
	ins, err := hist.InsertOne(ctx, bson.M{
		"projectName": name, "version": p.Version, "hash": d.Hash, "deployedAt": d.At, "deployedBy": by,
		"comment": comment, "description": p.Description, "mainTask": p.MainTask, "tasks": nonNil(p.Tasks),
		"sources": nonNil(p.Sources), "inputs": nonNil(p.Inputs), "state": nonNil(p.State),
		"commandOutputs": nonNil(p.CommandOutputs), "tags": nonNil(p.Tags), "methods": nonNil(p.Methods),
	})
	if err != nil {
		return nil, err
	}
	// only while the working copy is still the checked version
	res, err := coll.UpdateOne(ctx, bson.M{"name": name, "version": version}, bson.M{"$set": bson.M{"deployed": d}})
	if err == nil && res.MatchedCount == 0 {
		err = fmt.Errorf("%w: %q was saved again during the deploy", ErrChanged, name)
	}
	if err != nil {
		_, _ = hist.DeleteOne(ctx, bson.M{"_id": ins.InsertedID})
		return nil, err
	}
	return d, nil
}

// EnsureIndexes creates the indexes of the project collections, named as
// in mongo_seed/b_create-db.js (the same keys under another name would fail).
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	if _, err := db.Collection(ProjectsCollection).Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "name", Value: 1}}, Options: options.Index().SetUnique(true).SetName("iec61131ProjectsNameIndex"),
	}); err != nil {
		return err
	}
	_, err := db.Collection(HistoryCollection).Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "projectName", Value: 1}, {Key: "version", Value: -1}}, Options: options.Index().SetName("iec61131ProjectHistoryIndex"),
	})
	return err
}

// nonNil stores empty lists as [] rather than null, so the documents read
// the same from every client.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
