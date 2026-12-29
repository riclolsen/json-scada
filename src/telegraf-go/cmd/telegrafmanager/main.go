/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// The TELEGRAF protocol driver of JSON-SCADA.
//
// Usage: telegrafmanager [instance] [log level] [config file]
//
// JS_TELEGRAF_BIN is the absolute path of telegraf, by default the one next to
// this program.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"telegraf-go/internal/manager"

	"github.com/riclolsen/json-scada/src/go-common/jsconfig"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
)

const version = "0.2.0"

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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := manager.Run(ctx, cfg, args.InstanceNumber); err != nil {
		jslog.Log(jslog.LevelNoLog, "Error: %v", err)
		return 1
	}
	return 0
}
