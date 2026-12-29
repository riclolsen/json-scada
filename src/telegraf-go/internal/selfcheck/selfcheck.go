/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package selfcheck tries a telegraf executable against every managed input of
// the catalog, without a database and without contacting any target.
package selfcheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"

	"telegraf-go/internal/catalog"
	"telegraf-go/internal/child"
	"telegraf-go/internal/config"
	"telegraf-go/internal/render"
	"telegraf-go/internal/secrets"
)

const (
	number  = 1
	address = "127.0.0.1:1"
)

// sample values that satisfy the required settings of the catalog
var samples = map[string]any{
	"hostport": "127.0.0.1:502",
	"secret":   "check",
	"oidList":  []string{"uptime=1.3.6.1.2.1.1.3.0"},
}

var agent = secrets.SNMPAgent{Agent: "udp://127.0.0.1:161", Version: 3, SecName: "check",
	AuthProtocol: "SHA", AuthPassword: "checkpassword", PrivProtocol: "AES", PrivPassword: "checkpassword"}

// Run checks the executable of path, or the default one when it is empty. The
// report has one line for the version and one for each input.
func Run(ctx context.Context, path string) (report []string, err error) {
	bin, err := child.Executable(path)
	if err != nil {
		return nil, fmt.Errorf("telegraf not found: %w", err)
	}
	version, err := child.Version(ctx, bin)
	if err != nil {
		return nil, err
	}
	report = append(report, fmt.Sprintf("Telegraf %s: %s", version, bin))
	dir, err := os.MkdirTemp("", "jsonscada-telegraf-check-*")
	if err != nil {
		return report, err
	}
	defer os.RemoveAll(dir)

	refused := 0
	for _, plugin := range catalog.Plugins() {
		p, _ := catalog.Lookup(plugin)
		if !slices.Contains(p.Platforms, runtime.GOOS) {
			continue
		}
		if err := check(ctx, bin, dir, p); err != nil {
			refused++
			report = append(report, fmt.Sprintf("%s: refused: %v", p.Plugin, err))
			continue
		}
		report = append(report, p.Plugin+": accepted")
	}
	if refused > 0 {
		return report, errors.New("this telegraf does not take every input")
	}
	return report, nil
}

func check(ctx context.Context, bin, dir string, p catalog.Profile) error {
	settings := map[string]any{}
	for name, s := range p.Settings {
		if !s.Required {
			continue
		}
		key := s.Type
		if key == "string" {
			key = s.Format
		}
		value, ok := samples[key]
		if !ok {
			return fmt.Errorf("no sample for the setting %q", name)
		}
		settings[name] = value
	}
	text, err := json.Marshal(map[string]any{
		"version": 1, "mode": "managed", "limits": map[string]any{},
		"input":   map[string]any{"plugin": p.Plugin, "intervalMs": 10000, "settings": settings},
		"mapping": map[string]any{"namespace": "CHECK"},
	})
	if err != nil {
		return err
	}
	options, err := config.ParseOptions(string(text))
	if err != nil {
		return err
	}
	file, err := render.Config([]config.Connection{{Number: number, Options: options}}, address,
		map[int]secrets.SNMPAgent{number: agent})
	if err != nil {
		return err
	}
	files, err := child.WriteConfig(dir, file)
	if err != nil {
		return err
	}
	env := []string{render.TokenEnv(number) + "=check", render.SecretEnv(number) + "=mongodb://127.0.0.1:27017/"}
	for part, value := range map[string]string{render.PartAgent: agent.Agent, render.PartName: agent.SecName,
		render.PartAuth: agent.AuthPassword, render.PartPriv: agent.PrivPassword} {
		env = append(env, render.SecretEnv(number, part)+"="+value)
	}
	return child.Check(ctx, bin, files.Config, env)
}
