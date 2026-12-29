/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// The TELEGRAF protocol driver of JSON-SCADA.
//
// Usage: telegrafmanager [instance] [log level] [config file]
//
// This version checks the configuration and exits. It collects nothing.
package main

import (
	"context"
	"os"

	"telegraf-go/internal/manager"

	"github.com/riclolsen/json-scada/src/go-common/jsconfig"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
)

const version = "0.1.0"

func main() { os.Exit(run(os.Args)) }

func run(argv []string) int {
	defer jslog.Flush()
	jslog.Log(jslog.LevelNoLog, "{json:scada} TELEGRAF Driver - Version %s", version)
	args := jsconfig.ParseArgs(argv)
	cfg, path, err := jsconfig.LoadResolved(jsconfig.DefaultConfigFilePath, jsconfig.WindowsFallbackPath, args.ConfigFilePath)
	jslog.Log(jslog.LevelNoLog, "Config - Config File: %s", path)
	if err != nil {
		jslog.Log(jslog.LevelNoLog, "Config - Error: %v", err)
		return 1
	}
	client, db, err := jsmongo.ConnectAndPing(cfg)
	if err != nil {
		jslog.Log(jslog.LevelNoLog, "MongoDB - Error: %v", err)
		return 1
	}
	defer func() { _ = client.Disconnect(context.Background()) }()
	if err := manager.Check(context.Background(), db, args.InstanceNumber, cfg.NodeName); err != nil {
		jslog.Log(jslog.LevelNoLog, "Config - Error: %v", err)
		return 1
	}
	jslog.Log(jslog.LevelNoLog, "Config - Valid. Collection is not implemented in this version.")
	return 0
}
