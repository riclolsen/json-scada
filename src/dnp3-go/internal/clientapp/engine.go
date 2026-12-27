/*
 * DNP3 Client Protocol driver for {json:scada}, in Go.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

// Startup and the session lifecycle. Ports of main(), configureMaster() and
// the activation half of processRedundancy().

package clientapp

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"dnp3-go/internal/dnp3sec"
	"dnp3-go/internal/dnp3util"

	"github.com/riclolsen/json-scada/src/go-common/jsredundancy"

	"github.com/riclolsen/json-scada/src/go-common/jsconfig"
	"github.com/riclolsen/json-scada/src/go-common/jsfiles"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"
	"github.com/riclolsen/json-scada/src/go-common/jssecevents"

	dnp3 "github.com/dscsystems/go-dnp3"
	"github.com/dscsystems/go-dnp3/master"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Session tuning. Except for responseTimeout, these are opendnp3 defaults.
const (
	// The bus can miss a null unsolicited response sent before it registers
	// the station. Allow the outstation's five-second confirmation window
	// to expire and the deferred startup integrity read to finish.
	responseTimeout = 10 * time.Second
	taskRetryPeriod = 5 * time.Second
	keepAlivePeriod = 30 * time.Second
	// linkTimeout and linkRetries apply on serial, where link confirmation is
	// on.
	linkTimeout = time.Second
	linkRetries = 3
	// timeSyncPeriod is how often the clock is written while connected. The
	// stack does not act on the outstation's NEED_TIME indication and the
	// indication cannot be inspected from outside the module, so the sync is
	// scheduled instead (deviation D3).
	timeSyncPeriod = 60 * time.Second
	// statsPeriod is how often connection statistics are refreshed.
	statsPeriod = 5 * time.Second
	// identifyTimeout bounds the read of an outstation's device attributes.
	identifyTimeout = 30 * time.Second
)

// Engine is the running driver.
type Engine struct {
	cfg            jsconfig.Config
	instanceNumber int

	conns  []*Connection
	byNum  map[int]*Connection
	groups []*dnp3util.Group

	queue      *ValueQueue
	redundancy *jsredundancy.Controller
	// files runs the file transfers (files.go), nil when none enables them.
	files *jsfiles.Manager

	// scanGate holds the values of the suppressed points (scangate.go).
	scanGate   jsscan.Gate[valueKey, Dnp3Value]
	scanLoader jsscan.Loader
}

// Run starts the driver and blocks until it is signalled to stop.
func Run(args jsconfig.Args, cfg jsconfig.Config) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	e := &Engine{
		cfg:            cfg,
		instanceNumber: args.InstanceNumber,
		byNum:          map[int]*Connection{},
		queue:          NewValueQueue(),
	}

	cli, db, err := jsmongo.ConnectAndWait(ctx, cfg)
	if err != nil {
		jslog.Fatal("Error connecting to MongoDB - %v", err)
	}

	if err := loadInstance(ctx, db, args.InstanceNumber, !args.LogLevelFromCLI); err != nil {
		jslog.Fatal("%v", err)
	}
	if args.LogLevelFromCLI {
		jslog.Log(jslog.LevelDetailed,
			"Main: Keeping CLI log level override after loading instance configuration.")
	} else {
		jslog.Log(jslog.LevelDetailed,
			"Main: Effective log level loaded from instance configuration.")
	}

	conns, err := loadConnections(ctx, db, args.InstanceNumber)
	if err != nil {
		jslog.Fatal("%v", err)
	}
	_ = cli.Disconnect(context.Background())

	e.conns = conns
	for _, c := range conns {
		e.byNum[c.ProtocolConnectionNumber] = c
	}

	// Security events go to secEvents; each connection reports under its own
	// identity, its bus under the first connection's.
	secWriter := jssecevents.NewWriter(0)
	go secWriter.Run(ctx, cfg)
	for _, c := range conns {
		c.setupSecurity(secWriter, jssecevents.Origin{ProtocolDriver: ProtocolDriverName,
			ProtocolDriverInstanceNumber: args.InstanceNumber, ProtocolConnectionNumber: c.ProtocolConnectionNumber,
			ConnectionName: c.Name, NodeName: cfg.NodeName})
	}

	if err := e.buildChannels(); err != nil {
		jslog.Fatal("%v", err)
	}

	// The sessions are not started here: they start when redundancy makes this
	// node active, which is the equivalent of the C++ driver creating every
	// master in the disabled state.
	jslog.Log(jslog.LevelDetailed,
		"Main: All connections configured; waiting for redundancy activation.")

	e.scanGate.Returned = e.scanReturned
	e.redundancy = &jsredundancy.Controller{
		Config:         cfg,
		DriverName:     ProtocolDriverName,
		InstanceNumber: args.InstanceNumber,
		OnActivate:     func() { e.startSessions(ctx) },
		OnDeactivate:   e.deactivate,
		OnInstance:     e.scanInstance,
		OnTick:         func(db *mongo.Database) { e.writeStats(ctx, db) },
		// parity: the C++ driver defaults to active when there is no instance
		// document, so a single-node system with an incomplete configuration
		// still runs. The takeover rule itself is the shared one.
		MissingInstanceActive: true,
	}

	for _, c := range conns {
		if !c.Files.Enabled {
			continue
		}
		_, filesDB, err := jsmongo.ConnectAndWait(ctx, cfg)
		if err != nil {
			jslog.Fatal("Error connecting to MongoDB - %v", err)
		}
		e.files = e.fileManager(filesDB, cfg.NodeName)
		go e.files.Run(ctx)
		break
	}

	go e.mongoUpdateLoop(ctx)
	jslog.Log(jslog.LevelBasic, "Main: processMongo thread started.")
	go e.commandsLoop(ctx)
	jslog.Log(jslog.LevelBasic, "Main: processMongoCmd thread started.")
	go e.redundancy.Run(ctx)
	jslog.Log(jslog.LevelBasic, "Main: processRedundancy thread started.")
	go e.linkWatchLoop(ctx)
	go e.scanGate.Run(ctx, e.sendHeld)

	jslog.Log(jslog.LevelBasic, "Main: Entering main loop...")

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)

	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-sigs:
			jslog.Log(jslog.LevelNoLog, "Exiting application!")
			cancel()
			e.stopSessions()
			for _, g := range e.groups {
				g.Close()
			}
			e.queue.Close()
			jslog.Flush()
			return
		case <-ticker.C:
			jslog.Log(jslog.LevelDetailed, "Main: Still running...")
		}
	}
}

// buildChannels groups the connections onto shared buses and hands each one the
// channel its session will run on.
func (e *Engine) buildChannels() error {
	specs := make([]dnp3util.StationSpec, 0, len(e.conns))
	for _, c := range e.conns {
		specs = append(specs, dnp3util.StationSpec{
			ConnectionNumber:  c.ProtocolConnectionNumber,
			Name:              c.Name,
			LocalLinkAddress:  c.LocalLinkAddress,
			RemoteLinkAddress: c.RemoteLinkAddress,
			Channel:           c.ChannelSpec(),
			AllowedRemoteIPs:  nil, // a master does not filter its peers
			ScanHint:          c.shortestScanPeriod(),
			Security:          c.policy,
		})
	}

	groups, err := dnp3util.BuildGroups(specs, true)
	if err != nil {
		return err
	}
	e.groups = groups

	for _, g := range groups {
		for num, ch := range g.Channels {
			conn := e.byNum[num]
			conn.Chan = ch
			conn.Group = g
			jslog.Log(jslog.LevelDetailed, "Main: Channel created for %s", conn.Name)
			jslog.Log(jslog.LevelBasic, "%s - Connection configured.", conn.Name)
		}
	}
	return nil
}

// startSessions builds and runs a master session per connection. Called when
// this node becomes the active one.
func (e *Engine) startSessions(ctx context.Context) {
	for _, conn := range e.conns {
		if conn.Session() != nil {
			continue
		}
		cfg := master.Config{
			LocalAddr:          uint16(conn.LocalLinkAddress),
			RemoteAddr:         uint16(conn.RemoteLinkAddress),
			ResponseTimeout:    responseTimeout,
			TaskRetryPeriod:    taskRetryPeriod,
			KeepAlive:          keepAlivePeriod,
			IntegrityOnStartup: true,
			Log:                jslog.NewStackLogger(conn.Name),
			Security:           conn.policy,
		}
		if conn.Files.Enabled && conn.Username != "" {
			cfg.FileCredentials = &master.FileCredentials{User: conn.Username, Password: conn.Password}
		}
		if conn.EnableUnsolicited {
			cfg.DisableUnsolOnStartup = false
			cfg.UnsolClassMask = dnp3.Class123
		} else {
			cfg.DisableUnsolOnStartup = true
			cfg.UnsolClassMask = 0
		}
		if conn.ConnectionMode == dnp3util.ModeSerial {
			cfg.UseLinkConfirms = true
			cfg.LinkRetries = linkRetries
			cfg.LinkTimeout = linkTimeout
		}

		session := master.New(cfg, newSOEHandler(conn, e.receive))
		sctx, cancel := context.WithCancel(ctx)
		conn.setSession(session, cancel)

		jslog.Log(jslog.LevelDetailed, "%s - Starting master session...", conn.Name)
		go func(conn *Connection, session *master.Session, sctx context.Context) {
			if err := session.Run(sctx, conn.Chan); err != nil && sctx.Err() == nil {
				jslog.Log(jslog.LevelBasic, "%s - Session stopped: %v", conn.Name, err)
			}
		}(conn, session, sctx)

		e.startScans(sctx, conn, session)
		if conn.TimeSyncMode > 0 {
			go e.timeSyncLoop(sctx, conn, session)
		}
	}
}

// stopSessions cancels every session. Called when this node goes to standby and
// on shutdown.
func (e *Engine) stopSessions() {
	for _, conn := range e.conns {
		conn.stopSession()
	}
}

// deactivate stops the sessions when this node goes to standby and drops the
// values not yet written. The node now active polls the same devices and
// writes the same tags: values held back here, by a MongoDB outage for
// instance, are older than its own and must not be written over them.
func (e *Engine) deactivate() {
	e.stopSessions()
	e.scanGate.Drop(func(valueKey) bool { return true })
	if n := e.queue.Discard(); n > 0 {
		jslog.Log(jslog.LevelBasic,
			"Redundancy - %d value(s) not yet written discarded on going to standby", n)
	}
}

// standby reports whether this node is not the active one, and so must not
// write measurements.
func (e *Engine) standby() bool {
	return e.redundancy != nil && !e.redundancy.Active()
}

// connByNumber finds a connection by its protocolConnectionNumber.
func (e *Engine) connByNumber(n int) *Connection {
	return e.byNum[n]
}

// linkWatchLoop notices a connection losing its link and invalidates its
// points, the way the C++ ChannelListener does on a channel close.
func (e *Engine) linkWatchLoop(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		for _, conn := range e.conns {
			if e.observeLink(conn) {
				// Through the value queue: written after the values received
				// before the drop, before those of the next connection, and
				// retried like them.
				e.dropHeld(conn.ProtocolConnectionNumber)
				e.queue.Push(Dnp3Value{ConnNumber: conn.ProtocolConnectionNumber, Invalidate: true})
			}
		}
	}
}

// observeLink records a connection's link state and reports whether its points
// must now be invalidated.
//
// Only a link lost while this node is active does that. Going to standby stops
// the sessions too, and that drop must leave the points alone: a node is
// deactivated because the other node has become active, which by then is
// polling the same devices and writing the same tags, and an invalidation here
// would mark them all invalid until each one next changed.
func (e *Engine) observeLink(conn *Connection) bool {
	session := conn.Session()
	now := session != nil && session.Connected()
	conn.connected.Store(now)
	was := conn.wasConnected
	conn.wasConnected = now

	switch {
	case was && !now:
		running := session != nil && (e.redundancy == nil || e.redundancy.Active())
		if !running {
			jslog.Log(jslog.LevelBasic, "%s - Channel state: CLOSED (standby)", conn.Name)
			return false
		}
		jslog.Log(jslog.LevelBasic, "%s - Channel state: CLOSED", conn.Name)
		return true
	case !was && now:
		jslog.Log(jslog.LevelBasic, "%s - Channel state: OPEN", conn.Name)
	}
	if now {
		// A session built on reactivation counts from 1 again, so the count
		// alone would match the previous session's and skip identification.
		if n := session.Stats().Connections; session != conn.identifiedSession || n != conn.identifiedConn {
			conn.identifiedSession = session
			conn.identifiedConn = n
			go identify(conn, session, n)
		}
	}
	return false
}

// setupSecurity gives a connection its security reporter, state and go-dnp3
// policy.
func (c *Connection) setupSecurity(w *jssecevents.Writer, origin jssecevents.Origin) {
	rep := dnp3sec.NewReporter(w, origin, "client", c.PeerIdentification)
	rep.Drop = dnp3sec.DropClientRefusals
	c.Sec = dnp3sec.NewClient(rep, c.storedIdentity)
	c.policy = rep.Policy()
}

// peerWait bounds the wait for go-dnp3 to describe an outstation that just
// connected: the session reports Connected before its MAC lookup (bounded at
// 200 ms) is done.
const peerWait = 3 * time.Second

// identify records the outstation of connection n of a session, which just
// came up: its address, MAC and certificate as go-dnp3 saw them, and the
// device attributes (group 0) it reports about itself. It gives up when the
// session has reconnected meanwhile: that connection is identified itself.
func identify(conn *Connection, session *master.Session, n uint64) {
	if conn.Sec == nil || session == nil {
		return
	}
	p, ok := session.PeerInfo()
	for deadline := time.Now().Add(peerWait); !ok && time.Now().Before(deadline); {
		time.Sleep(50 * time.Millisecond)
		p, ok = session.PeerInfo()
	}
	if !ok {
		jslog.Log(jslog.LevelDetailed, "%s - The outstation's address is not known", conn.Name)
	}
	if session.Stats().Connections != n {
		return
	}
	gen, read := conn.Sec.Connected(p, conn.RemoteLinkAddress)
	if !read {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), identifyTimeout)
	defer cancel()
	attrs, err := session.ReadAttributes(ctx)
	if err != nil {
		jslog.Log(jslog.LevelDetailed, "%s - Device attributes not read: %v", conn.Name, err)
	}
	conn.Sec.Attributes(gen, attrs, err)
}
