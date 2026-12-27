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
	"syscall"
	"time"

	"modbus-go/internal/drv"
	"modbus-go/internal/mbsec"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsredundancy"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"
	"github.com/riclolsen/json-scada/src/go-common/jssecevents"
	"github.com/riclolsen/json-scada/src/go-common/jsstats"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// App identifies the client driver.
var App = drv.AppDefs{
	Name:      "MODBUS",
	EnvPrefix: "JS_MODBUS_",
	Version:   "0.4.2",
	Msg:       "{json:scada} - Modbus Client Driver (Go)",
}

// BindingsReloadPeriod is how often the tag bindings are re-read while active.
const BindingsReloadPeriod = 60 * time.Second

// ManagedConnection is one driver connection as Run drives it.
type ManagedConnection interface {
	Start()
	Stop()
	// Revoke drops the commands received while this node was active.
	Revoke()
	StatsEntry() jsstats.Entry
	// Scan is the gate of the suppressed points.
	Scan() *ScanGate
	Reload(context.Context, *mongo.Collection) error
}

// Factory builds a connection from its protocolConnections document.
type Factory func(context.Context, bson.M, *mongo.Collection, *mongo.Collection, *jssecevents.Writer, jssecevents.Origin, func() bool) ManagedConnection

// Main runs the driver with the full os.Args; it returns the process exit code.
func Main(argv []string) int { return Run(argv, App, newManagedConnection) }

func newManagedConnection(ctx context.Context, d bson.M, rtColl, cmdColl *mongo.Collection, secWriter *jssecevents.Writer, origin jssecevents.Origin, active func() bool) ManagedConnection {
	cfg := Normalize(d)

	if err := cfg.Validate(); err != nil {
		jslog.Log(jslog.LevelNoLog, "%s: %v; using %s", cfg.Name, err, ModeTCP)
	}
	conn := NewConnection(cfg, MongoSink{Coll: rtColl})
	conn.Commands = MongoCommands{Coll: cmdColl, Name: cfg.Name}
	conn.SetSecurity(&mbsec.Reporter{W: secWriter, Role: "client", Origin: origin}, rtColl)
	conn.Active = active
	if cfg.AutoCreateTags {
		if err := AutoCreateTags(ctx, cfg, MongoTags{Coll: rtColl}); err != nil {
			jslog.Log(jslog.LevelNoLog, "%s: auto-tag error: %v", cfg.Name, err)
		}
	}
	conn.LoadBindings = func(ctx context.Context) {
		if err := loadBindings(ctx, conn, rtColl); err != nil {
			jslog.Log(jslog.LevelNoLog, "%s: bindings load error: %v", cfg.Name, err)
		}
	}
	conn.LoadBindings(ctx)
	return conn
}

// Reload implements ManagedConnection.
func (c *Connection) Reload(ctx context.Context, rt *mongo.Collection) error {
	return loadBindings(ctx, c, rt)
}

// StatsEntry implements ManagedConnection.
func (c *Connection) StatsEntry() jsstats.Entry {
	snapshot := c.Stats()
	stats := snapshot.BSON()
	if id := c.PeerIdentity(); id != nil {
		stats["peerIdentity"] = id
	}
	return jsstats.Entry{ConnectionNumber: c.Cfg.ProtocolConnectionNumber, Stats: stats, Label: c.Cfg.Name, IsConnected: jsstats.Bool(snapshot.Status == "connected")}
}

// Run runs a client driver built on this lifecycle (MODBUS, SUNSPEC): start-up,
// instance document, connections, redundancy, statistics, bindings reload and
// the security event writer.
func Run(argv []string, app drv.AppDefs, factory Factory) int {
	s := drv.Start(app, argv)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	jslog.Log(jslog.LevelNoLog, "Mongo - Connecting...")
	cli, db, err := jsmongo.ConnectAndWait(ctx, s.Config)
	if err != nil {
		return 0
	}
	defer func() { _ = cli.Disconnect(context.Background()) }()
	jslog.Log(jslog.LevelNoLog, "Mongo - Connected.")

	if _, err := drv.EnsureInstance(ctx, db, app, s); err != nil {
		jslog.Log(jslog.LevelNoLog, "Redundancy - Error: %v", err)
	}
	if drv.InstanceDisabled(ctx, db, app, s.Instance) {
		jslog.Log(jslog.LevelNoLog, "Instance %d of %s is disabled. Exiting.", s.Instance, app.Name)
		jslog.Flush()
		return 0
	}

	connColl := db.Collection(jsmongo.ProtocolConnectionsCollectionName)
	rtColl := db.Collection(jsmongo.RealtimeDataCollectionName)
	cmdColl := db.Collection(jsmongo.CommandsQueueCollectionName)

	fctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	docs, err := jsmongo.FindAll(fctx, connColl, bson.M{
		"protocolDriver": app.Name, "protocolDriverInstanceNumber": s.Instance, "enabled": true,
	})
	cancel()
	if err != nil {
		jslog.Log(jslog.LevelNoLog, "Error reading connections: %v", err)
		return -1
	}
	if len(docs) == 0 {
		jslog.Log(jslog.LevelNoLog, "No enabled connections found for driver %s instance %d. Exiting.", app.Name, s.Instance)
		jslog.Flush()
		return 0
	}

	keep := drv.KeepRunning(ctx, db, app, s.Instance, s.Config.NodeName, docs)

	var ctl *jsredundancy.Controller
	active := func() bool { return ctl != nil && ctl.Active() }

	secWriter := jssecevents.NewWriter(0)
	wctx, stopWriter := context.WithCancel(context.Background())
	defer stopWriter()
	go secWriter.Run(wctx, s.Config)

	var conns []ManagedConnection
	var numbers []int
	seen := map[float64]bool{}
	for _, d := range docs {
		cfg := Normalize(d)
		if seen[cfg.ProtocolConnectionNumber] {
			continue
		}
		seen[cfg.ProtocolConnectionNumber] = true
		origin := jssecevents.Origin{ProtocolDriver: app.Name, ProtocolDriverInstanceNumber: s.Instance, ProtocolConnectionNumber: int(cfg.ProtocolConnectionNumber), ConnectionName: jsmongo.GetString(d, "name", app.Name+"-"+drv.AnyString(cfg.ProtocolConnectionNumber)), NodeName: s.Config.NodeName}
		conn := factory(ctx, d, rtColl, cmdColl, secWriter, origin, active)
		conns = append(conns, conn)
		numbers = append(numbers, int(cfg.ProtocolConnectionNumber))
		jslog.Log(jslog.LevelNoLog, "Loaded connection %s %q mode=%s", drv.AnyString(cfg.ProtocolConnectionNumber), cfg.Name, cfg.ConnectionMode)
	}

	statsWriter := jsstats.Writer{
		NodeName: s.Config.NodeName,
		Timeout:  10 * time.Second,
		OnError: func(e jsstats.Entry, err error) {
			jslog.Log(jslog.LevelNoLog, "Stats write error: %v", err)
		},
	}
	loader := jsscan.Loader{Connections: numbers, Apply: func(now time.Time, docs []bson.M) {
		for _, c := range conns {
			c.Scan().Apply(now, docs)
		}
	}}
	ctl = &jsredundancy.Controller{
		OnInstance:            loader.Tick,
		Config:                s.Config,
		DriverName:            app.Name,
		InstanceNumber:        s.Instance,
		MissingInstanceActive: true,
		OnActivate: func() {
			jslog.Log(jslog.LevelNoLog, "Driver - Becoming ACTIVE, starting connections.")
			for _, c := range conns {
				c.Start()
			}
		},
		OnDeactivate: func() {
			jslog.Log(jslog.LevelNoLog, "Driver - Becoming INACTIVE, stopping connections.")
			deactivate(conns, keep)
		},
		OnTick: func(db *mongo.Database) {
			entries := make([]jsstats.Entry, 0, len(conns))
			for _, c := range conns {
				e := c.StatsEntry()
				c.Scan().AddStats(e.Stats, &loader)
				entries = append(entries, e)
			}
			statsWriter.Write(ctx, db.Collection(jsmongo.ProtocolConnectionsCollectionName), entries)
		},
	}
	startStandby(conns, keep)
	go ctl.Run(ctx)
	go drv.WatchInstanceEnabled(ctx, db, app, s.Instance, stop)

	t := time.NewTicker(BindingsReloadPeriod)
	defer t.Stop()
loop:
	for {
		select {
		case <-ctx.Done():
			break loop
		case <-t.C:
			if !ctl.Active() {
				continue
			}
			for _, c := range conns {
				if err := c.Reload(ctx, rtColl); err != nil {
					jslog.Log(jslog.LevelNoLog, "Bindings reload error: %v", err)
				}
			}
		}
	}
	jslog.Log(jslog.LevelNoLog, "Driver - shutting down...")
	for _, c := range conns {
		c.Stop()
	}
	// deliver the security events queued so far
	stopWriter()
	select {
	case <-secWriter.Done():
	case <-time.After(3 * time.Second):
	}
	jslog.Flush()
	return 0
}

func loadBindings(ctx context.Context, c *Connection, rt *mongo.Collection) error {
	fctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	docs, err := jsmongo.FindAll(fctx, rt, bson.M{
		"protocolSourceConnectionNumber": c.Cfg.ProtocolConnectionNumber,
		"origin":                         bson.M{"$ne": "command"},
	})
	if err != nil {
		return err
	}
	c.SetBindings(docs)
	return nil
}

// startStandby starts the connections of a node that is not yet active, with
// keepProtocolRunningWhileInactive: a node that starts as standby gets no
// deactivation. Until activated they write nothing.
func startStandby(conns []ManagedConnection, keep bool) {
	if !keep {
		return
	}
	for _, c := range conns {
		c.Start()
	}
}

// deactivate ends the node's term; the connections go on polling with
// keepProtocolRunningWhileInactive.
func deactivate(conns []ManagedConnection, keep bool) {
	for _, c := range conns {
		c.Revoke()
		if !keep {
			c.Stop()
		}
	}
}
