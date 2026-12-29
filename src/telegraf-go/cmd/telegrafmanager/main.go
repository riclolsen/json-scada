/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// The TELEGRAF protocol driver of JSON-SCADA.
//
// Usage: telegrafmanager [instance] [log level] [config file]
//
//	telegrafmanager check-telegraf [path of telegraf]
//
// JS_TELEGRAF_BIN is the absolute path of telegraf, by default the one next to
// this program or of the installation. JS_TELEGRAF_SECRETS is the secrets file,
// by default telegraf-secrets.json next to the configuration file.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"telegraf-go/internal/manager"
	"telegraf-go/internal/selfcheck"

	"github.com/riclolsen/json-scada/src/go-common/jsconfig"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
)

const (
	version     = "0.2.0"
	secretsFile = "telegraf-secrets.json"
)

func main() { os.Exit(run(os.Args)) }

func run(argv []string) int {
	defer jslog.Flush()
	if len(argv) > 1 && argv[1] == "check-telegraf" {
		return checkTelegraf(argv[2:])
	}
	jslog.Log(jslog.LevelNoLog, "{json:scada} TELEGRAF Driver - Version %s", version)
	args := jsconfig.ParseArgs(argv)
	cfg, path, err := jsconfig.LoadResolved(jsconfig.DefaultConfigFilePath, jsconfig.WindowsFallbackPath, args.ConfigFilePath)
	jslog.Log(jslog.LevelNoLog, "Config - Config File: %s", path)
	if err != nil {
		jslog.Log(jslog.LevelNoLog, "Config - Error: %v", err)
		return 1
	}
	if os.Getenv(manager.SecretsEnv) == "" {
		file, err := filepath.Abs(filepath.Join(filepath.Dir(path), secretsFile))
		if err == nil {
			err = os.Setenv(manager.SecretsEnv, file)
		}
		if err != nil {
			jslog.Log(jslog.LevelNoLog, "Config - Error: %v", err)
			return 1
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := manager.Run(ctx, cfg, args.InstanceNumber); err != nil {
		jslog.Log(jslog.LevelNoLog, "Error: %v", err)
		return 1
	}
	return 0
}

// checkTelegraf says whether an executable takes the configuration of every
// managed input, to be used before an update replaces the installed one.
func checkTelegraf(args []string) int {
	path := os.Getenv(manager.BinaryEnv)
	if len(args) > 0 {
		path = args[0]
	}
	report, err := selfcheck.Run(context.Background(), path)
	for _, line := range report {
		fmt.Println(line)
	}
	if err != nil {
		fmt.Println("Error:", err)
		return 1
	}
	return 0
}
