/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"ads-go/internal/drv"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmodel"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsredundancy"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"
	"github.com/riclolsen/json-scada/src/go-common/jssecevents"
	"github.com/riclolsen/json-scada/src/go-common/jsstats"
	"github.com/riclolsen/json-scada/src/go-common/jstags"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// App identifies the driver.
var App = drv.AppDefs{
	Name:      "ADS",
	EnvPrefix: "JS_ADS_",
	Version:   "0.3.0",
	Msg:       "{json:scada} - Beckhoff ADS Client Driver (Go)",
}

// bindingsReloadPeriod is how often the tag bindings are re-read while active.
const bindingsReloadPeriod = 60 * time.Second

// newManagedConnection builds a connection on the MongoDB collections.
func newManagedConnection(doc, inst bson.M, rt, cmds *mongo.Collection, w *jssecevents.Writer,
	origin jssecevents.Origin, active func() bool) *Connection {
	cfg := Normalize(doc)
	cfg.applyInstance(inst)
	c := NewConnection(cfg, MongoSink{Coll: rt})
	c.ConfigErr = cfg.Validate()
	c.Commands = MongoCommands{Coll: cmds, Name: cfg.Name}
	c.Active = active
	c.Tags = MongoTags{Coll: rt, ConnNumber: cfg.ConnNumber, Keys: new(jstags.KeyAllocator)}
	origin.ProtocolConnectionNumber, origin.ConnectionName = int(cfg.ConnNumber), cfg.Name
	c.SetSecurity(w, origin, rt)
	c.seedIdentity(jsmongo.GetDoc(jsmongo.GetDoc(doc, "stats"), "peerIdentity"))
	c.LoadBindings = func(ctx context.Context) ([]bson.M, error) {
		fctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return jsmongo.FindAll(fctx, rt, bson.M{
			"protocolSourceConnectionNumber": cfg.ConnNumber,
		})
	}
	return c
}

// startStandby starts the connections kept running while the node is not
// active: a node that starts as standby gets no deactivation.
func startStandby(conns []*Connection) {
	for _, c := range conns {
		if c.Cfg.KeepProtocolRunningWhileInactive {
			c.StartStandby()
		}
	}
}

// statsEntry is the connection's statistics update.
func (c *Connection) statsEntry(l *jsscan.Loader) jsstats.Entry {
	st, online := c.StatsDoc()
	c.addScanStats(st, l)
	return jsstats.Entry{ConnectionNumber: c.Cfg.ConnNumber, Label: c.Cfg.Name, Stats: st, IsConnected: jsstats.Bool(online)}
}

// Main runs the driver with the full os.Args; it returns the process exit code.
func Main(argv []string) int {
	s := drv.Start(App, argv)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	defer jslog.Flush()

	jslog.Log(jslog.LevelNoLog, "Mongo - Connecting...")
	cli, db, err := jsmongo.ConnectAndWait(ctx, s.Config)
	if err != nil {
		return 0
	}
	defer func() { _ = cli.Disconnect(context.Background()) }()
	jslog.Log(jslog.LevelNoLog, "Mongo - Connected.")

	if _, err := drv.EnsureInstance(ctx, db, App, s); err != nil {
		jslog.Log(jslog.LevelNoLog, "Redundancy - Error: %v", err)
	}
	if drv.InstanceDisabled(ctx, db, App, s.Instance) {
		jslog.Log(jslog.LevelNoLog, "Instance %d of %s is disabled. Exiting.", s.Instance, App.Name)
		return 0
	}

	inst, err := drv.InstanceDoc(ctx, db, App, s.Instance)
	if err != nil {
		jslog.Log(jslog.LevelNoLog, "Redundancy - Instance config not read: %v", err)
	}

	if !jsmodel.NodeAllowed(jsmodel.InstanceFromDoc(inst), s.Config.NodeName) {
		inst = nil // the redundancy control ends the driver: start nothing before it
	}

	connColl := db.Collection(jsmongo.ProtocolConnectionsCollectionName)
	rtColl := db.Collection(jsmongo.RealtimeDataCollectionName)
	cmdColl := db.Collection(jsmongo.CommandsQueueCollectionName)

	fctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	docs, err := jsmongo.FindAll(fctx, connColl, bson.M{
		"protocolDriver": App.Name, "protocolDriverInstanceNumber": s.Instance, "enabled": true,
	})
	cancel()
	if err != nil {
		jslog.Log(jslog.LevelNoLog, "Error reading connections: %v", err)
		return -1
	}
	if len(docs) == 0 {
		jslog.Log(jslog.LevelNoLog, "No enabled connections found for driver %s instance %d. Exiting.", App.Name, s.Instance)
		return 0
	}

	var ctl *jsredundancy.Controller
	active := func() bool { return ctl != nil && ctl.Active() }

	// the events have their own context: they are still written on shutdown
	secWriter := jssecevents.NewWriter(0)
	secCtx, secStop := context.WithCancel(context.Background())
	go secWriter.RunWith(secCtx, db.Collection(jssecevents.CollectionName))
	defer func() {
		secStop()
		<-secWriter.Done()
	}()
	origin := jssecevents.Origin{ProtocolDriver: App.Name, ProtocolDriverInstanceNumber: s.Instance, NodeName: s.Config.NodeName}

	var conns []*Connection
	seen := map[float64]bool{}
	for _, d := range docs {
		n := drv.Num(d, "protocolConnectionNumber", 0)
		if seen[n] {
			continue
		}
		seen[n] = true
		c := newManagedConnection(d, inst, rtColl, cmdColl, secWriter, origin, active)
		conns = append(conns, c)
		jslog.Log(jslog.LevelNoLog, "Loaded connection %s %q", drv.JSNumberString(n), c.Cfg.Name)
	}
	markSharedRouters(conns)
	for _, c := range conns {
		if err := c.Reload(ctx); err != nil {
			jslog.Log(jslog.LevelBasic, "%s: bindings load error: %v", c.Cfg.Name, err)
		}
	}

	statsWriter := jsstats.Writer{
		NodeName: s.Config.NodeName,
		Timeout:  10 * time.Second,
		OnError: func(_ jsstats.Entry, err error) {
			jslog.Log(jslog.LevelNoLog, "Stats write error: %v", err)
		},
	}
	each := func(f func(*Connection)) {
		var wg sync.WaitGroup
		for _, c := range conns {
			wg.Go(func() { f(c) })
		}
		wg.Wait()
	}
	var loader jsscan.Loader
	for _, c := range conns {
		loader.Connections = append(loader.Connections, int(c.Cfg.ConnNumber))
	}
	loader.Apply = func(now time.Time, docs []bson.M) {
		for _, c := range conns {
			c.applySuppressions(now, docs)
		}
	}
	ctl = &jsredundancy.Controller{
		OnInstance:            loader.Tick,
		Config:                s.Config,
		DriverName:            App.Name,
		InstanceNumber:        s.Instance,
		MissingInstanceActive: true,
		OnActivate: func() {
			jslog.Log(jslog.LevelNoLog, "Driver - Becoming ACTIVE, starting connections.")
			each((*Connection).Start)
		},
		OnDeactivate: func() {
			jslog.Log(jslog.LevelNoLog, "Driver - Becoming INACTIVE, stopping connections.")
			each((*Connection).Suspend)
		},
		OnTick: func(db *mongo.Database) {
			entries := make([]jsstats.Entry, 0, len(conns))
			for _, c := range conns {
				entries = append(entries, c.statsEntry(&loader))
			}
			statsWriter.Write(ctx, db.Collection(jsmongo.ProtocolConnectionsCollectionName), entries)
		},
	}
	startStandby(conns)
	go ctl.Run(ctx)

	go drv.WatchInstanceEnabled(ctx, db, App, s.Instance, stop)

	t := time.NewTicker(bindingsReloadPeriod)
	defer t.Stop()
loop:
	for {
		select {
		case <-ctx.Done():
			break loop
		case <-t.C:
			for _, c := range conns {
				if !ctl.Active() && !c.Cfg.KeepProtocolRunningWhileInactive {
					continue
				}
				if err := c.Reload(ctx); err != nil && ctx.Err() == nil {
					jslog.Log(jslog.LevelNoLog, "Bindings reload error: %v", err)
				}
			}
		}
	}
	jslog.Log(jslog.LevelNoLog, "Driver - shutting down...")
	each((*Connection).Stop)
	return 0
}
