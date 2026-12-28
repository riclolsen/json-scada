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
	"strings"
	"sync"
	"syscall"
	"time"

	"sparkplugb-go/internal/drv"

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
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// App identifies the driver.
var App = drv.AppDefs{
	Name:      "SPARKPLUG-B",
	EnvPrefix: "JS_SPARKPLUGB_",
	Version:   "0.1.0",
	Msg:       "{json:scada} - Sparkplug B Driver (Go)",
}

// bindingsReloadPeriod is how often the tags of the hosts and the applications
// are read again while active.
const bindingsReloadPeriod = 60 * time.Second

// newManagedConnection builds a connection on the MongoDB collections.
func newManagedConnection(doc bson.M, instance int, db *mongo.Database, w *jssecevents.Writer, origin jssecevents.Origin,
	active func() bool) *Connection {
	cfg := Normalize(doc)
	rt, cmds := db.Collection(jsmongo.RealtimeDataCollectionName), db.Collection(jsmongo.CommandsQueueCollectionName)
	c := NewConnection(cfg, MongoSink{Coll: rt})
	c.ConfigErr = cfg.Validate()
	c.Active = active
	origin.ProtocolConnectionNumber, origin.ConnectionName = int(cfg.ConnNumber), cfg.Name
	c.SetSecurity(w, origin, rt)
	if cfg.Role == RoleEdgeNode {
		c.Points = MongoPoints{Points: rt, Commands: cmds, Cfg: cfg}
		c.BdSeq = MongoBdSeq{Coll: db.Collection(jsmongo.ProtocolDriverInstancesCollectionName), Instance: instance,
			ConnNumber: cfg.ConnNumber}
		return c
	}
	c.Commands = MongoCommands{Coll: cmds, Name: cfg.Name}
	c.Tags = MongoTags{Coll: rt, ConnNumber: cfg.ConnNumber, Keys: &jstags.KeyAllocator{}}
	c.LoadBindings = func(ctx context.Context, values bool) ([]bson.M, error) {
		fields := bson.M{}
		for k := range bindingFields {
			fields[k] = 1
		}
		if values {
			fields["sourceDataUpdate"] = 1
		}
		fctx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		return jsmongo.FindAll(fctx, rt, bson.M{
			"protocolSourceConnectionNumber": cfg.ConnNumber,
			"origin":                         bson.M{"$ne": "command"},
		}, options.Find().SetProjection(fields))
	}
	c.LoadOwnNodes = func(ctx context.Context) (map[string]bool, error) {
		fctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		docs, err := jsmongo.FindAll(fctx, db.Collection(jsmongo.ProtocolConnectionsCollectionName), bson.M{
			"protocolDriver": bson.M{"$in": bson.A{App.Name, "MQTT-SPARKPLUG-B"}}, "enabled": true,
		})
		return ownNodes(docs), err
	}
	return c
}

// ownNodes are the edge nodes that the connections of this system publish.
func ownNodes(docs []bson.M) map[string]bool {
	out := map[string]bool{}
	for _, d := range docs {
		// MQTT-SPARKPLUG-B publishes the IDs as they are stored
		group, node := drv.Str(d, "groupId", ""), drv.Str(d, "edgeNodeId", "")
		if d["protocolDriver"] == App.Name {
			// as that connection reads them, without the warnings of Normalize
			str := func(key string) string { return strings.TrimSpace(drv.Str(d, key, "")) }
			c := Config{GroupID: str("groupId"), EdgeNodeID: str("edgeNodeId"), ScadaHostID: str("scadaHostId")}
			c.setRole(str("sparkplugRole"))
			if c.Role != RoleEdgeNode {
				continue
			}
			group, node = c.GroupID, c.EdgeNodeID
		}
		if group == "" || node == "" {
			continue
		}
		out[nodeKey(group, node)] = true
	}
	return out
}

// statsEntry is the connection's statistics update.
func (c *Connection) statsEntry(l *jsscan.Loader) jsstats.Entry {
	st, online := c.StatsDoc()
	if c.Cfg.Role != RoleEdgeNode {
		c.addScanStats(st, l)
	}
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
	if jsmodel.NodeAllowed(jsmodel.InstanceFromDoc(inst), s.Config.NodeName) &&
		drv.Bool(inst, "keepProtocolRunningWhileInactive", false) {
		jslog.Log(jslog.LevelNoLog, "keepProtocolRunningWhileInactive is ignored: only the active node connects")
	}

	fctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	docs, err := jsmongo.FindAll(fctx, db.Collection(jsmongo.ProtocolConnectionsCollectionName), bson.M{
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

	secWriter := jssecevents.NewWriter(0)
	wctx, stopWriter := context.WithCancel(context.Background())
	defer stopWriter()
	go secWriter.Run(wctx, s.Config)

	var conns []*Connection
	seen := map[float64]bool{}
	for _, d := range docs {
		origin := jssecevents.Origin{ProtocolDriver: App.Name, ProtocolDriverInstanceNumber: s.Instance, NodeName: s.Config.NodeName}
		n := drv.Num(d, "protocolConnectionNumber", 0)
		if seen[n] {
			continue
		}
		seen[n] = true
		c := newManagedConnection(d, s.Instance, db, secWriter, origin, active)
		conns = append(conns, c)
		jslog.Log(jslog.LevelNoLog, "Loaded connection %s %q, role %s", drv.JSNumberString(n), c.Cfg.Name, c.Cfg.Role)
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
		if c.Cfg.Role != RoleEdgeNode {
			loader.Connections = append(loader.Connections, int(c.Cfg.ConnNumber))
		}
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
				if !ctl.Active() || c.Cfg.Role == RoleEdgeNode || c.ConfigErr != nil {
					continue
				}
				if err := c.Reload(ctx); err != nil && ctx.Err() == nil {
					jslog.Log(jslog.LevelNoLog, "%s: tags reload error: %v", c.Cfg.Name, err)
				}
			}
		}
	}
	jslog.Log(jslog.LevelNoLog, "Driver - shutting down...")
	each((*Connection).Stop)
	// deliver the security events queued so far
	stopWriter()
	select {
	case <-secWriter.Done():
	case <-time.After(3 * time.Second):
	}
	return 0
}
