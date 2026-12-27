/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Command alarm-analytics is the {json:scada} alarm analytics service.
//
//	alarm-analytics [instance] [logLevel] [configFile]
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/riclolsen/json-scada/src/go-common/jsconfig"
	"github.com/riclolsen/json-scada/src/go-common/jslog"

	"alarm-analytics/internal/service"
)

func main() {
	jslog.SetLevel(jslog.LevelBasic)
	args := jsconfig.ParseArgs(os.Args)
	jslog.Log(jslog.LevelNoLog, "{json:scada} Alarm Analytics - Version %s", service.Version)
	cfg, path, err := jsconfig.LoadResolved("../conf/json-scada.json", "/json-scada/conf/json-scada.json", args.ConfigFilePath)
	if err != nil {
		jslog.Fatal("%v", err)
	}
	jslog.Log(jslog.LevelNoLog, "Config file %s, instance %d, node %s", path, args.InstanceNumber, cfg.NodeName)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	s := &service.Service{Config: cfg, Instance: args.InstanceNumber}
	if err := s.Run(ctx); err != nil {
		jslog.Fatal("%v", err)
	}
	jslog.Flush()
}
