/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package manager

import (
	"context"
	"fmt"
	"os"
	"sync"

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

// secretsFile gives a function that reads the secrets file, at most once. track
// records the file the collectors have seen.
func (m *Manager) secretsFile(track bool) func() (secrets.File, error) {
	return sync.OnceValues(func() (secrets.File, error) {
		file, err := secrets.Load(os.Getenv(SecretsEnv))
		if track {
			m.secretsSum.Store(&file.Sum)
		}
		return file, err
	})
}

// secretOf gives the secret of an input of the catalog. needed is false for
// one without it.
func (m *Manager) secretOf(c config.Connection, load func() (secrets.File, error)) (s secret, needed bool, err error) {
	in := c.Options.Input
	p, _ := catalog.Lookup(in.Plugin)
	setting, def, ok := p.Secret()
	if !ok {
		return secret{}, false, nil
	}
	file, err := load()
	if err != nil {
		return secret{}, true, err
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

// one renders the configuration of a single connection, with its secrets.
func (m *Manager) one(ctx context.Context, c config.Connection, address string, load func() (secrets.File, error)) ([]byte, secret, error) {
	if !c.Options.Own() {
		sec, needed, err := m.secretOf(c, load)
		if err != nil {
			return nil, secret{}, err
		}
		p := plan{secrets: map[int]secret{}}
		if needed {
			p.secrets[c.Number] = sec
		}
		file, err := render.Config([]config.Connection{c}, address, p.agents())
		return file, sec, err
	}
	kind, name := pluginOf(c)
	d, err := m.describe(ctx, kind, name)
	if err != nil {
		return nil, secret{}, err
	}
	f, err := render.Plugin(c, address, d)
	if err != nil {
		return nil, secret{}, err
	}
	sec := secret{env: f.Texts}
	if len(f.Secrets) > 0 {
		file, err := load()
		if err != nil {
			return nil, secret{}, err
		}
		for variable, name := range f.Secrets {
			value, redact, err := file.Value(name, m.cfg.MongoConnectionString)
			if err != nil {
				return nil, secret{}, err
			}
			sec.env[variable] = value
			sec.redact = append(sec.redact, redact...)
		}
	}
	return f.Text, sec, nil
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
