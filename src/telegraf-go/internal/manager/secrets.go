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
// a managed connection. needed is false for an input without one.
func (m *Manager) secretResolver() func(config.Connection) (s secret, needed bool, err error) {
	var file secrets.File
	var loaded bool
	var loadErr error
	load := func() {
		if !loaded {
			loaded = true
			file, loadErr = secrets.Load(os.Getenv(SecretsEnv))
			m.secretsSum.Store(&file.Sum)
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
		value, err := file.Get(name)
		if err != nil {
			return secret{}, true, err
		}
		if def.Format != catalog.SecretFormatMongoDB {
			return secret{}, true, fmt.Errorf("unsupported secret format %q", def.Format)
		}
		redact, err := secrets.MongoDBURI(value, m.cfg.MongoConnectionString)
		if err != nil {
			return secret{}, true, fmt.Errorf("secret %q: %w", name, err)
		}
		return secret{value, redact}, true, nil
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
