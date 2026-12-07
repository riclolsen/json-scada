/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package app is the IEC61131 driver process: start-up, the driver
// instance and its redundancy, one Connection (PLC resource) per enabled
// protocolConnections document, the commands change stream and the
// statistics.
package app

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"iec61131-go/internal/commands"
	"iec61131-go/internal/drv"
	"iec61131-go/internal/project"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsredundancy"
	"github.com/riclolsen/json-scada/src/go-common/jssecevents"
	"github.com/riclolsen/json-scada/src/go-common/jsstats"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Run is the driver: `iec61131-runtime [instance] [logLevel] [configFile]`.
// It returns the process exit code.
func Run(args []string) int {
	s := drv.Start(args)
	slog.SetDefault(jslog.NewStackLogger("nautilus"))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	jslog.Log(jslog.LevelNoLog, "Mongo - Connecting...")
	cli, db, err := jsmongo.ConnectAndWait(ctx, s.Config)
	if err != nil {
		return 0
	}
	defer func() { _ = cli.Disconnect(context.Background()) }()
	jslog.Log(jslog.LevelNoLog, "Mongo - Connected.")

	if err := drv.EnsureInstance(ctx, db, s); err != nil {
		jslog.Log(jslog.LevelNoLog, "Redundancy - Error: %v", err)
	}
	if drv.InstanceDisabled(ctx, db, s.Instance) {
		jslog.Log(jslog.LevelNoLog, "Instance %d of %s is disabled. Exiting.", s.Instance, drv.DriverName)
		jslog.Flush()
		return 0
	}
	ictx, cancel := context.WithTimeout(ctx, 30*time.Second)
	if err := project.EnsureIndexes(ictx, db); err != nil {
		jslog.Log(jslog.LevelBasic, "Project collections - index error: %v", err)
	}
	docs, err := jsmongo.FindAll(ictx, db.Collection(jsmongo.ProtocolConnectionsCollectionName), bson.M{
		"protocolDriver": drv.DriverName, "protocolDriverInstanceNumber": s.Instance, "enabled": true,
	})
	cancel()
	if err != nil {
		jslog.Log(jslog.LevelNoLog, "Error reading connections: %v", err)
		return -1
	}
	if len(docs) == 0 {
		jslog.Log(jslog.LevelNoLog, "No enabled connections found for driver %s instance %d. Exiting.", drv.DriverName, s.Instance)
		jslog.Flush()
		return 0
	}

	var ctl *jsredundancy.Controller
	env := &Env{
		DB: db, NodeName: s.Config.NodeName, Instance: s.Instance, ConfDir: filepath.Dir(s.ConfigPath),
		Active:    func() bool { return ctl != nil && ctl.Active() },
		SecEvents: jssecevents.NewWriter(0),
	}
	wctx, stopWriter := context.WithCancel(context.Background())
	defer stopWriter()
	go env.SecEvents.Run(wctx, s.Config)

	var conns []*Connection
	seen := map[int]bool{}
	handlers := map[int]func(bson.M){}
	for _, d := range docs {
		cfg := Normalize(d, env.ConfDir)
		if seen[cfg.Number] {
			continue
		}
		seen[cfg.Number] = true
		c := NewConnection(env, cfg)
		conns = append(conns, c)
		handlers[cfg.Number] = c.CommandHandler
		jslog.Log(jslog.LevelNoLog, "Loaded connection %d %q project %q (%s)", cfg.Number, cfg.Name, cfg.ProjectName, cfg.ProjectSource)
	}

	statsWriter := jsstats.Writer{
		NodeName: s.Config.NodeName,
		Timeout:  10 * time.Second,
		OnError: func(e jsstats.Entry, err error) {
			jslog.Log(jslog.LevelBasic, "Stats write error (%s): %v", e.Label, err)
		},
	}
	ctl = &jsredundancy.Controller{
		Config:         s.Config,
		DriverName:     drv.DriverName,
		InstanceNumber: s.Instance,
		OnActivate:     func() { jslog.Log(jslog.LevelNoLog, "Driver - Becoming ACTIVE, PLC resources scan.") },
		OnDeactivate:   func() { jslog.Log(jslog.LevelNoLog, "Driver - Becoming INACTIVE, PLC resources stand by.") },
		OnTick: func(db *mongo.Database) {
			entries := make([]jsstats.Entry, 0, len(conns))
			for _, c := range conns {
				entries = append(entries, c.StatsEntry())
			}
			statsWriter.Write(ctx, db.Collection(jsmongo.ProtocolConnectionsCollectionName), entries)
		},
	}
	go ctl.Run(ctx)
	go drv.WatchInstanceEnabled(ctx, db, s.Instance, stop)
	go commands.Watch(ctx, db.Collection(jsmongo.CommandsQueueCollectionName), handlers)

	var wg sync.WaitGroup
	for _, c := range conns {
		wg.Add(1)
		go func() { defer wg.Done(); c.Run(ctx) }()
	}
	<-ctx.Done()
	jslog.Log(jslog.LevelNoLog, "Driver - shutting down...")
	wg.Wait()
	stopWriter()
	select {
	case <-env.SecEvents.Done():
	case <-time.After(3 * time.Second):
	}
	jslog.Flush()
	return 0
}
