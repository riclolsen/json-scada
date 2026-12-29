/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package manager

import (
	"fmt"
	"os"

	"telegraf-go/internal/catalog"
	"telegraf-go/internal/config"
	"telegraf-go/internal/render"
	"telegraf-go/internal/secrets"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
)

// allowPlainHTTP takes the host setting of the external listener.
func allowPlainHTTP() {
	if os.Getenv(PlainHTTPEnv) == "true" {
		config.AllowPlainHTTP = true
		jslog.Log(jslog.LevelNoLog, "%s: external listeners may serve without TLS", PlainHTTPEnv)
	}
}

// secretResolver reads the secrets file, at most once, and gives the secret of
// a managed connection. needed is false for an input without one. track
// records the file the collector has seen.
func (m *Manager) secretResolver(track bool) func(config.Connection) (s secret, needed bool, err error) {
	var file secrets.File
	var loaded bool
	var loadErr error
	load := func() {
		if !loaded {
			loaded = true
			file, loadErr = secrets.Load(os.Getenv(SecretsEnv))
			if track {
				m.secretsSum.Store(&file.Sum)
			}
		}
	}
	return func(c config.Connection) (secret, bool, error) {
		in := c.Options.Input
		p, _ := catalog.Lookup(in.Plugin)
		setting, def, ok := p.Secret()
		if !ok {
			return secret{}, false, nil
		}
		load()
		if loadErr != nil {
			return secret{}, true, loadErr
		}
		name, _ := in.Settings[setting].(string)
		switch def.Format {
		case catalog.SecretFormatMongoDB:
			value, err := file.Get(name)
			if err != nil {
				return secret{}, true, err
			}
			redact, err := secrets.MongoDBURI(value, m.cfg.MongoConnectionString)
			if err != nil {
				return secret{}, true, fmt.Errorf("secret %q: %w", name, err)
			}
			return secret{env: map[string]string{render.SecretEnv(c.Number): value}, redact: redact}, true, nil
		case catalog.SecretFormatSNMP:
			a, err := file.SNMP(name)
			if err != nil {
				return secret{}, true, err
			}
			env := map[string]string{}
			for part, value := range map[string]string{render.PartAgent: a.Agent, render.PartCommunity: a.Community,
				render.PartName: a.SecName, render.PartAuth: a.AuthPassword, render.PartPriv: a.PrivPassword} {
				if value != "" {
					env[render.SecretEnv(c.Number, part)] = value
				}
			}
			return secret{env: env, redact: a.Redact(), snmp: &a}, true, nil
		}
		return secret{}, true, fmt.Errorf("unsupported secret format %q", def.Format)
	}
}

// secretsChanged says whether the secrets file differs from what the collector
// has read. It is false while no input has needed it.
func (m *Manager) secretsChanged() bool {
	old := m.secretsSum.Load()
	if old == nil {
		return false
	}
	f, _ := secrets.Load(os.Getenv(SecretsEnv))
	return f.Sum != *old
}
