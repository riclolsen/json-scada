/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package app

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"iec61131-go/internal/autotag"
	"iec61131-go/internal/commands"
	"iec61131-go/internal/engine"
	"iec61131-go/internal/mongoio"
	"iec61131-go/internal/project"
	"iec61131-go/internal/retainstore"

	"github.com/riclolsen/json-scada/src/go-common/jscommands"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsrtdata"
	"github.com/riclolsen/json-scada/src/go-common/jssecevents"
	"github.com/riclolsen/json-scada/src/go-common/jsstats"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Periods of the connection supervisor.
var (
	ProjectPollPeriod = 2 * time.Second
	BindingsReload    = 30 * time.Second
	DiagPeriod        = 5 * time.Second
	MonitorPeriod     = 250 * time.Millisecond
	// OutputRefreshPeriod republishes steady outputs so they do not expire
	// (the invalidDetectTimeout of created tags is three times as long).
	OutputRefreshPeriod = 5 * time.Minute
)

// Env is what every connection of the process shares.
type Env struct {
	DB        *mongo.Database
	NodeName  string
	Instance  int
	ConfDir   string
	Active    func() bool // redundancy
	SecEvents *jssecevents.Writer
}

// Connection is one PLC resource: a protocolConnections document, the
// project it runs and the nautilus runtime running it.
type Connection struct {
	env    *Env
	origin jssecevents.Origin

	cfgMu sync.RWMutex
	cfg   Config

	mu        sync.Mutex
	res       *engine.Resource
	io        *mongoio.Driver
	out       *commands.Outbound
	stopRun   context.CancelFunc
	runDone   chan struct{}
	cancelObs func()
	proj      *project.Project
	hash      string // hash of the running project + build key
	version   int
	lastErr   string
	pendHash  string           // file mode: hash seen once, applied when seen twice
	dbHash    string           // MongoDB mode: deployed.hash last loaded
	dbProj    *project.Project // ... and the snapshot it identifies
	dbVer     int
	diagIDs   map[string]any
	setpoints map[string]bool // lower-case setpoint roots

	retain *retainstore.Store
	cmdCh  chan bson.M

	faulted     atomic.Bool // outputs currently published invalid
	wasRunning  atomic.Bool
	wasActive   atomic.Bool
	autotagWait atomic.Bool     // tags not created yet: the node was standby at deploy
	methodBusy  map[string]bool // lower-case method names being run
	cmdApplied  atomic.Uint64
	cmdRejected atomic.Uint64
	rejThrottle jssecevents.Throttle
}

// NewConnection prepares a connection; Run starts it.
func NewConnection(env *Env, cfg Config) *Connection {
	c := &Connection{
		env: env, cfg: cfg,
		origin: jssecevents.Origin{ProtocolDriver: "IEC61131", ProtocolDriverInstanceNumber: env.Instance,
			ProtocolConnectionNumber: cfg.Number, ConnectionName: cfg.Name, NodeName: env.NodeName},
		retain: &retainstore.Store{Coll: env.DB.Collection(project.RetainCollection), ConnNumber: cfg.Number,
			ProjectName: cfg.ProjectName, NodeName: env.NodeName},
		cmdCh:       make(chan bson.M, 256),
		rejThrottle: jssecevents.Throttle{Every: 10 * time.Minute},
	}
	return c
}

// Config returns the current configuration.
func (c *Connection) Config() Config {
	c.cfgMu.RLock()
	defer c.cfgMu.RUnlock()
	return c.cfg
}

func (c *Connection) logf(lvl int, f string, a ...any) {
	jslog.Log(lvl, "%s: %s", c.Config().Name, fmt.Sprintf(f, a...))
}

func (c *Connection) rt() *mongo.Collection {
	return c.env.DB.Collection(jsmongo.RealtimeDataCollectionName)
}

// running reports whether the PLC should scan: active node, connection
// enabled and run mode.
func (c *Connection) running() bool {
	cfg := c.Config()
	return c.env.Active() && cfg.Enabled && cfg.RunMode == ModeRun
}

// CommandHandler is the commands.Watch handler of this connection.
func (c *Connection) CommandHandler(doc bson.M) {
	select {
	case c.cmdCh <- doc:
	default:
		if c.env.Active() {
			f := jscommands.FieldsFromDoc(doc)
			_ = jscommands.Cancel(context.Background(), c.env.DB.Collection(jsmongo.CommandsQueueCollectionName), f.ID, "command queue full")
		}
	}
}

// Run supervises the connection until ctx ends.
func (c *Connection) Run(ctx context.Context) {
	go c.commandLoop(ctx)
	c.poll(ctx, true)

	projectT := time.NewTicker(ProjectPollPeriod)
	reloadT := time.NewTicker(BindingsReload)
	diagT := time.NewTicker(DiagPeriod)
	monT := time.NewTicker(MonitorPeriod)
	defer projectT.Stop()
	defer reloadT.Stop()
	defer diagT.Stop()
	defer monT.Stop()
	for {
		select {
		case <-ctx.Done():
			c.shutdown()
			return
		case <-projectT.C:
			c.poll(ctx, false)
		case <-reloadT.C:
			if err := c.reloadBindings(ctx); err != nil {
				c.logf(jslog.LevelBasic, "bindings reload error: %v", err)
			}
		case <-diagT.C:
			c.publishDiagnostics(ctx)
			c.refreshOutputs()
		case <-monT.C:
			c.monitor()
			if c.autotagWait.Load() && c.env.Active() {
				// became active: redeploy so the tags are created and bound
				// (a failed poll leaves the hash empty, so the next one retries)
				c.autotagWait.Store(false)
				c.mu.Lock()
				c.hash = ""
				c.mu.Unlock()
				c.poll(ctx, true)
			}
		}
	}
}

// poll re-reads the connection document and the project, and redeploys
// when either changed what must run.
func (c *Connection) poll(ctx context.Context, first bool) {
	if doc, err := c.readConnDoc(ctx); err == nil && doc != nil {
		nc := Normalize(doc, c.env.ConfDir)
		c.cfgMu.Lock()
		old := c.cfg
		c.cfg = nc
		c.cfgMu.Unlock()
		if old.RunMode != nc.RunMode {
			c.logf(jslog.LevelNoLog, "run mode %s -> %s", old.RunMode, nc.RunMode)
			c.secEvent("plc.mode_changed", "notice", "changed", "run mode "+nc.RunMode, "")
		}
		if old.Enabled != nc.Enabled {
			c.logf(jslog.LevelNoLog, "connection enabled %v -> %v", old.Enabled, nc.Enabled)
			c.secEvent("plc.mode_changed", "notice", "changed", fmt.Sprintf("connection enabled %v", nc.Enabled), "")
		}
	}
	cfg := c.Config()
	p, version, err := c.loadProject(ctx, cfg)
	if err != nil {
		if msg := err.Error(); msg != c.lastErrSet(msg) || first {
			c.logf(jslog.LevelBasic, "project %q: %v", cfg.ProjectName, err)
		}
		return
	}
	key := p.Hash() + "|" + cfg.buildKey()
	c.mu.Lock()
	same := key == c.hash
	c.mu.Unlock()
	if same {
		return
	}
	if cfg.ProjectSource == SourceFile && !first {
		// a directory may be half written: apply a hash seen on two polls
		c.mu.Lock()
		stable := c.pendHash == key
		c.pendHash = key
		c.mu.Unlock()
		if !stable {
			return
		}
	}
	c.deploy(ctx, p, version, key)
}

func (c *Connection) lastErrSet(msg string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	prev := c.lastErr
	c.lastErr = msg
	return prev
}

func (c *Connection) readConnDoc(ctx context.Context) (bson.M, error) {
	fctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var doc bson.M
	err := c.env.DB.Collection(jsmongo.ProtocolConnectionsCollectionName).FindOne(fctx, bson.M{
		"protocolDriver": "IEC61131", "protocolConnectionNumber": jsmongo.AddrMatch(c.Config().Number),
	}).Decode(&doc)
	return doc, err
}

// loadProject reads the project the connection must run.
func (c *Connection) loadProject(ctx context.Context, cfg Config) (*project.Project, int, error) {
	if cfg.ProjectName == "" && cfg.ProjectDir == "" {
		return nil, 0, errors.New("no projectName configured")
	}
	if cfg.ProjectSource == SourceFile {
		p, err := project.LoadDir(cfg.ProjectDir)
		if err != nil {
			return nil, 0, err
		}
		return p, 0, nil
	}
	fctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	coll := c.env.DB.Collection(project.ProjectsCollection)
	hash, err := project.DeployedHash(fctx, coll, cfg.ProjectName)
	if err != nil {
		return nil, 0, err
	}
	// the cached snapshot is the deployed one, whether or not it runs: a
	// deploy that failed to bind is retried by poll (its key differs from
	// c.hash), not hidden behind the project still running
	c.mu.Lock()
	unchanged := c.dbProj != nil && hash != "" && hash == c.dbHash
	cur, ver := c.dbProj, c.dbVer
	c.mu.Unlock()
	if unchanged {
		return cur, ver, nil
	}
	d, err := project.LoadDeployed(fctx, coll, cfg.ProjectName)
	if err != nil {
		return nil, 0, err
	}
	c.mu.Lock()
	c.dbHash, c.dbProj, c.dbVer = hash, &d.Project, d.Version
	c.mu.Unlock()
	return &d.Project, d.Version, nil
}

// deploy analyzes, binds and builds the project, then swaps it in for the
// running one. On any error the running project keeps running.
func (c *Connection) deploy(ctx context.Context, p *project.Project, version int, key string) {
	cfg := c.Config()
	a := engine.Analyze(p)
	for _, d := range a.Diagnostics {
		c.logf(jslog.LevelBasic, "project %s: %s", p.Name, d)
	}
	if !a.OK() {
		c.deployFailed(ctx, p, version, key, a.Diagnostics)
		return
	}

	b, err := c.loadBindings(ctx, a, p)
	if err != nil {
		c.logf(jslog.LevelBasic, "bindings error: %v", err)
		return // retried on the next poll
	}
	// tags are created and their declared properties written by the active
	// node only; a standby redeploys once it becomes active
	tagWork := cfg.AutoCreateTags || len(p.Tags) > 0 || len(p.Methods) > 0
	c.autotagWait.Store(tagWork && !c.env.Active())
	req := func() autotag.Request {
		return autotag.Request{
			ConnNumber: cfg.Number, ConnName: cfg.Name, Analysis: a, Skip: b.skip, Setpoints: b.writableState,
			Specs: p.Tags, Methods: p.Methods, Supervised: b.supervised, Commands: b.commands,
		}
	}
	actx, cancelTags := context.WithTimeout(ctx, 60*time.Second)
	defer cancelTags()
	if cfg.AutoCreateTags && c.env.Active() {
		n, err := autotag.Create(actx, c.rt(), req(), invalidDetectSeconds(p, cfg))
		if err != nil {
			c.logf(jslog.LevelBasic, "auto tags: %v", err)
		}
		if n > 0 {
			c.logf(jslog.LevelNoLog, "auto tags: %d tags created", n)
			if b, err = c.loadBindings(ctx, a, p); err != nil {
				c.logf(jslog.LevelBasic, "bindings error: %v", err)
				return
			}
		}
	}
	if (len(p.Tags) > 0 || len(p.Methods) > 0) && c.env.Active() {
		if n := autotag.ApplySpecs(actx, c.rt(), req()); n > 0 {
			c.logf(jslog.LevelNoLog, "tag properties: %d tags updated", n)
		}
	}

	scan := cfg.ScanPeriod()
	if scan <= 0 {
		scan = time.Duration(p.MainTask.ScanMs * float64(time.Millisecond))
	}
	io := &mongoio.Driver{
		Coll:        c.rt(),
		ConnNumber:  cfg.Number,
		Originator:  fmt.Sprintf("IEC61131|%d", cfg.Number),
		ReadTimeout: cfg.ReadTimeout(scan),
		MaxAge:      time.Duration(cfg.InputMaxAgeMs * float64(time.Millisecond)),
		MinInterval: time.Duration(cfg.OutputMinIntervalMs * float64(time.Millisecond)),
		Publishing:  c.running,
		Faulted:     c.faulted.Load,
	}
	io.SetBindings(b.inputs, b.outputs)

	res, warns, err := engine.Build(engine.Options{
		Analysis: a, Driver: io, Retain: c.retain, Leader: c.running, MainScan: cfg.ScanPeriod(),
		Binding: engine.Binding{Inputs: b.inputVars, Outputs: b.outputPaths, Setpoints: b.setpoints},
	})
	for _, d := range warns {
		c.logf(jslog.LevelBasic, "project %s: %s", p.Name, d)
	}
	if err != nil {
		c.deployFailed(ctx, p, version, key, append(a.Diagnostics, warns...))
		return
	}
	io.Reader = res.Read

	out := &commands.Outbound{
		Cmd: c.env.DB.Collection(jsmongo.CommandsQueueCollectionName), RT: c.rt(),
		Originator: fmt.Sprintf("IEC61131|%d", cfg.Number),
		Allowed:    func() bool { return c.running() && c.Config().AllowPlcCommands },
		Write:      func(path string, v any) error { return res.Write(path, v, "iec61131") },
		HasVar:     res.HasVar,
	}
	out.Init()
	out.SetTargets(ctx, p.CommandOutputs)

	// swap: stop the running resource (saving its retained state), then start the new one
	c.stopCurrent()
	c.retain.SetProjectName(p.Name) // the old resource saved under its own name
	runCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	cancelObs := res.OnScan(out.OnScan)
	go func() { res.Run(runCtx); close(done) }()
	go out.Run(runCtx)

	c.mu.Lock()
	c.res, c.io, c.out, c.stopRun, c.runDone, c.cancelObs = res, io, out, stop, done, cancelObs
	c.proj, c.version, c.hash, c.lastErr = p, version, key, ""
	c.diagIDs = b.diag
	c.setpoints = b.setpointSet
	c.mu.Unlock()
	c.faulted.Store(false)
	c.wasRunning.Store(false)

	c.logf(jslog.LevelNoLog, "project %s version %d deployed (%s), %d inputs, %d outputs, %d setpoints, scan %v",
		p.Name, version, short(p.Hash()), len(b.inputs), len(b.outputs), len(b.setpoints), scan)
	c.secEvent("plc.deployed", "notice", "deployed", fmt.Sprintf("project %s version %d %s", p.Name, version, short(p.Hash())), "")
	c.writeDeployStatus(ctx, p, version, true, nil, warns)
}

func short(h string) string {
	h = strings.TrimPrefix(h, "sha256:")
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

// invalidDetectSeconds is the invalidDetectTimeout (seconds, as the data
// processor reads it) of created supervised tags: three output refresh
// periods, or three scans when the scan is slower.
func invalidDetectSeconds(p *project.Project, cfg Config) float64 {
	scan := p.MainTask.ScanMs
	if cfg.ScanPeriodMs > 0 {
		scan = cfg.ScanPeriodMs
	}
	return math.Max(3*OutputRefreshPeriod.Seconds(), 3*scan/1000)
}

// refreshOutputs republishes the outputs that did not change for an
// OutputRefreshPeriod (the driver publishes only while running here).
func (c *Connection) refreshOutputs() {
	c.mu.Lock()
	io := c.io
	c.mu.Unlock()
	if io == nil {
		return
	}
	if err := io.RefreshStale(OutputRefreshPeriod); err != nil {
		c.logf(jslog.LevelDetailed, "output refresh: %v", err)
	}
}

func (c *Connection) deployFailed(ctx context.Context, p *project.Project, version int, key string, diags []engine.Diagnostic) {
	c.mu.Lock()
	c.hash = key // do not retry the same build every poll
	if c.proj == nil {
		// nothing running: keep the failed project as the reference so an
		// unchanged deployed hash is not reloaded every poll
		c.proj, c.version = p, version
	}
	c.mu.Unlock()
	var msgs []string
	for _, d := range diags {
		if d.Severity == engine.SevError {
			msgs = append(msgs, d.String())
		}
	}
	c.logf(jslog.LevelNoLog, "project %s version %d NOT deployed: %s", p.Name, version, strings.Join(msgs, "; "))
	c.secEvent("plc.deploy_failed", "warning", "rejected", fmt.Sprintf("project %s version %d", p.Name, version), strings.Join(msgs, "; "))
	c.writeDeployStatus(ctx, p, version, false, diags, nil)
}

// writeDeployStatus records the outcome per connection and node in the
// project document (MongoDB projects only).
func (c *Connection) writeDeployStatus(ctx context.Context, p *project.Project, version int, ok bool, errs, warns []engine.Diagnostic) {
	cfg := c.Config()
	if cfg.ProjectSource != SourceMongoDB {
		return
	}
	key := fmt.Sprintf("deployStatus.c%d_%s", cfg.Number, sanitizeKey(c.env.NodeName))
	diags := append(append([]engine.Diagnostic{}, errs...), warns...)
	fctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := c.env.DB.Collection(project.ProjectsCollection).UpdateOne(fctx, bson.M{"name": p.Name}, bson.M{"$set": bson.M{
		key: bson.M{"connection": cfg.Number, "node": c.env.NodeName, "version": version, "hash": p.Hash(), "ok": ok,
			"diagnostics": diags, "at": time.Now()},
	}})
	if err != nil {
		c.logf(jslog.LevelDetailed, "deploy status write: %v", err)
	}
}

func sanitizeKey(s string) string {
	r := strings.NewReplacer(".", "_", "$", "_", " ", "_")
	return r.Replace(s)
}

// stopCurrent stops the running resource and waits for it to end. The
// runtime saves its retained state as it stops (before done closes), so
// the next resource, which loads it when it starts leading, sees it.
func (c *Connection) stopCurrent() {
	c.mu.Lock()
	res, stop, done, cancelObs := c.res, c.stopRun, c.runDone, c.cancelObs
	c.res, c.stopRun, c.runDone, c.cancelObs = nil, nil, nil, nil
	c.mu.Unlock()
	if res == nil {
		return
	}
	if cancelObs != nil {
		cancelObs()
	}
	stop()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		c.logf(jslog.LevelBasic, "runtime did not stop in 10 s")
	}
}

func (c *Connection) shutdown() {
	c.mu.Lock()
	io := c.io
	c.mu.Unlock()
	cfg := c.Config()
	if io != nil && cfg.InvalidateOutputsOnFault && c.env.Active() {
		if err := io.SetInvalid(true); err != nil {
			c.logf(jslog.LevelBasic, "invalidating outputs: %v", err)
		}
	}
	c.stopCurrent()
}

// monitor follows run state and faults: outputs go invalid while the logic
// faults or the PLC is stopped, and valid again when it recovers.
func (c *Connection) monitor() {
	c.mu.Lock()
	res, io := c.res, c.io
	c.mu.Unlock()
	if res == nil || io == nil {
		return
	}
	_ = io.FlushPending()
	running := c.running()
	c.wasRunning.Store(running)
	if !c.env.Active() {
		if c.wasActive.Swap(false) {
			// the other node publishes now; republish everything on return
			io.Forget()
			c.faulted.Store(false)
		}
		return
	}
	c.wasActive.Store(true)
	cfg := c.Config()
	st := res.Stats()
	want := cfg.InvalidateOutputsOnFault && (st.Faulting || !running)
	if want != c.faulted.Load() {
		// faulted first: a scan publishing meanwhile uses the new flag
		c.faulted.Store(want)
		if err := io.SetInvalid(want); err != nil {
			c.faulted.Store(!want) // retried on the next tick
		} else {
			if st.Faulting && want {
				c.logf(jslog.LevelBasic, "logic fault: %s", st.LastError)
				c.secEvent("plc.fault", "warning", "observed", "logic fault", st.LastError)
			} else if !want {
				c.logf(jslog.LevelDetailed, "outputs valid again")
			}
		}
	}
}

// ------------------------------------------------------------- bindings

type bindings struct {
	inputs        []mongoio.InputBinding
	outputs       []mongoio.OutputBinding
	inputVars     []string
	outputPaths   []string
	setpoints     map[string]any
	setpointSet   map[string]bool
	writableState []string
	skip          map[string]bool
	diag          map[string]any
	supervised    []mongoio.ConnTag
	commands      []mongoio.ConnTag
}

// loadBindings reads the tags the project binds: inputs by name, and the
// connection's own supervised (output, diagnostic) and command tags.
func (c *Connection) loadBindings(ctx context.Context, a *engine.Analysis, p *project.Project) (*bindings, error) {
	cfg := c.Config()
	fctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	names := make([]string, 0, len(p.Inputs))
	for _, in := range p.Inputs {
		names = append(names, in.Tag)
	}
	refs, err := mongoio.ResolveTags(fctx, c.rt(), names)
	if err != nil {
		return nil, err
	}
	sup, cmds, err := mongoio.LoadConnTags(fctx, c.rt(), cfg.Number)
	if err != nil {
		return nil, err
	}
	b := &bindings{setpoints: map[string]any{}, setpointSet: map[string]bool{}, skip: map[string]bool{}, diag: map[string]any{},
		supervised: sup, commands: cmds}

	for _, in := range p.Inputs {
		v, ok := a.Var(in.Variable)
		name, kind, bits := in.Variable, engine.KindReal, 0
		if ok {
			name, kind, bits = v.Name, v.Kind, v.Bits
		}
		ib := mongoio.InputBinding{Variable: name, Tag: in.Tag, Field: in.Field, Kind: kind, Bits: bits}
		if ref, found := refs[in.Tag]; found {
			ib.ID = ref.ID
		} else {
			c.logf(jslog.LevelBasic, "input %s: tag %q not found", in.Variable, in.Tag)
		}
		b.inputVars = append(b.inputVars, name)
		b.skip[strings.ToLower(name)] = true
		if in.QualityVariable != "" {
			qn := in.QualityVariable
			if qv, ok := a.Var(qn); ok {
				qn = qv.Name
			}
			ib.QualityVariable = qn
			b.inputVars = append(b.inputVars, qn)
			b.skip[strings.ToLower(qn)] = true
		}
		b.inputs = append(b.inputs, ib)
	}
	for _, co := range p.CommandOutputs {
		for _, s := range []string{commands.SuffixDelivered, commands.SuffixAck, commands.SuffixFailed} {
			b.skip[strings.ToLower(co.Variable+s)] = true
		}
	}

	// setpoints: command tags of the connection and operator-writable state
	readback := map[string]mongoio.ConnTag{}
	for _, t := range sup {
		readback[strings.ToLower(t.Address)] = t
	}
	addSetpoint := func(root string, init any) {
		v, ok := a.Var(root)
		if !ok {
			b.setpoints[root] = init
			return
		}
		if _, dup := b.setpoints[v.Name]; dup && init == nil {
			return
		}
		if init == nil {
			if rb, ok := readback[strings.ToLower(v.Name)]; ok {
				switch v.Kind {
				case engine.KindString:
					init = rb.String
				case engine.KindBool:
					init = rb.Value != 0
				default:
					init = rb.Value
				}
			}
		}
		b.setpoints[v.Name] = init
		b.setpointSet[strings.ToLower(v.Name)] = true
	}
	for _, s := range p.State {
		if s.OperatorWritable {
			b.writableState = append(b.writableState, s.Variable)
			addSetpoint(s.Variable, s.Init)
		}
	}
	for _, t := range cmds {
		if strings.HasPrefix(t.Address, project.MethodAddressPrefix) {
			continue // starts a method (methods.go), not a setpoint
		}
		addSetpoint(project.RootName(t.Address), nil)
	}

	for _, t := range sup {
		if mongoio.IsDiagAddress(t.Address) {
			b.diag[strings.ToLower(t.Address)] = t.ID
			continue
		}
		v, ok := a.Var(project.RootName(t.Address))
		if !ok {
			c.logf(jslog.LevelDetailed, "tag %s: address %q is not a program variable", t.Tag, t.Address)
			continue
		}
		if b.skip[strings.ToLower(v.Name)] {
			c.logf(jslog.LevelBasic, "tag %s: address %q is an input; not published", t.Tag, t.Address)
			continue
		}
		b.outputs = append(b.outputs, mongoio.OutputBinding{ID: t.ID, Tag: t.Tag, Path: t.Address, Root: v.Name, TagType: t.Type})
		b.outputPaths = append(b.outputPaths, t.Address)
	}
	return b, nil
}

// reloadBindings re-resolves the tags (renamed, created, deleted tags) of
// the running project. A change of the variable roles needs a redeploy and
// is picked up by it; here only ids and paths are refreshed.
func (c *Connection) reloadBindings(ctx context.Context) error {
	c.mu.Lock()
	res, io, out, p := c.res, c.io, c.out, c.proj
	c.mu.Unlock()
	if res == nil || p == nil {
		return nil
	}
	b, err := c.loadBindings(ctx, res.Analysis(), p)
	if err != nil {
		return err
	}
	// keep only bindings whose roles did not change
	var outs []mongoio.OutputBinding
	for _, o := range b.outputs {
		if role, _, ok := res.RoleOf(o.Path); ok && (role == engine.RoleOutput || role == engine.RoleSetpoint) {
			outs = append(outs, o)
		}
	}
	io.SetBindings(b.inputs, outs)
	out.SetTargets(ctx, p.CommandOutputs)
	c.mu.Lock()
	c.diagIDs = b.diag
	c.mu.Unlock()
	return nil
}

// ---------------------------------------------------------- diagnostics

// publishDiagnostics writes the diagnostic tags (active node only).
func (c *Connection) publishDiagnostics(ctx context.Context) {
	if !c.env.Active() {
		return
	}
	c.mu.Lock()
	res, io, ids, version := c.res, c.io, c.diagIDs, c.version
	c.mu.Unlock()
	if res == nil || len(ids) == 0 {
		return
	}
	st := res.Stats()
	ioc := io.Counters()
	b2f := func(b bool) float64 {
		if b {
			return 1
		}
		return 0
	}
	vals := map[string]float64{
		"$running":         b2f(c.running() && st.IOHealthy && !st.Faulting),
		"$faulting":        b2f(st.Faulting),
		"$leading":         b2f(c.running()),
		"$scancount":       float64(st.Count),
		"$scanavgms":       st.AvgMs,
		"$scanmaxms":       st.MaxMs,
		"$readms":          st.ReadMs,
		"$execus":          st.ExecUs,
		"$writems":         st.WriteMs,
		"$latescans":       float64(st.LateScans),
		"$overruns":        float64(st.Overruns),
		"$ioerrors":        float64(st.IOErrors),
		"$logicerrors":     float64(st.LogicErrors),
		"$divzero":         float64(st.DivZero),
		"$inputsbad":       float64(ioc.InputsBad),
		"$deployedversion": float64(version),
	}
	now := time.Now()
	var models []mongo.WriteModel
	for addr, id := range ids {
		v, ok := vals[addr]
		if !ok {
			continue
		}
		u := jsrtdata.SourceDataUpdate{ValueAtSource: v, ValueStringAtSource: fmt.Sprint(v), TimeTag: now,
			Extra: bson.M{"originator": fmt.Sprintf("IEC61131|%d", c.Config().Number), "transientAtSource": false}}
		models = append(models, jsrtdata.UpdateOne(bson.M{"_id": id}, u))
	}
	if len(models) == 0 {
		return
	}
	wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err := c.rt().BulkWrite(wctx, models); err != nil {
		c.logf(jslog.LevelDetailed, "diagnostics write: %v", err)
	}
}

// StatsEntry is the connection's protocolConnections.stats update.
func (c *Connection) StatsEntry() jsstats.Entry {
	cfg := c.Config()
	c.mu.Lock()
	res, io, out, p, version, lastErr := c.res, c.io, c.out, c.proj, c.version, c.lastErr
	c.mu.Unlock()
	s := bson.M{"runMode": cfg.RunMode, "leading": c.running(), "commandsApplied": int64(c.cmdApplied.Load()),
		"commandsRejected": int64(c.cmdRejected.Load())}
	connected := false
	if lastErr != "" {
		s["projectError"] = lastErr
	}
	if res != nil {
		st := res.Stats()
		ioc := io.Counters()
		ob := out.Stats()
		connected = c.running() && st.IOHealthy && !st.Faulting && st.Count > 0
		more := bson.M{
			"projectName": p.Name, "deployedVersion": int64(version), "deployedHash": p.Hash(),
			"scanCount": int64(st.Count), "scanTargetMs": st.TargetMs, "scanAvgMs": st.AvgMs, "scanMaxMs": st.MaxMs,
			"readMs": st.ReadMs, "execUs": st.ExecUs, "writeMs": st.WriteMs, "jitterMs": st.JitterMs,
			"lateScans": int64(st.LateScans), "overruns": int64(st.Overruns), "ioErrors": int64(st.IOErrors),
			"logicErrors": int64(st.LogicErrors), "divZero": int64(st.DivZero), "faulting": st.Faulting,
			"lastError": st.LastError, "lastIOError": st.LastIOError, "retainErrors": int64(st.RetainErrs),
			"inputsBound": int64(len(io.Inputs())), "inputsBad": int64(ioc.InputsBad), "inputsUnresolved": int64(ioc.InputsUnresolved),
			"inputClamps": int64(ioc.Clamps), "outputsPublished": int64(ioc.Published), "outputWriteErrors": int64(ioc.WriteErrors),
			"plcCommandsIssued": int64(ob.Issued), "plcCommandsRefused": int64(ob.Refused), "plcCommandsDropped": int64(ob.Dropped),
			"plcCommandsAcked": int64(ob.Acked), "plcCommandsFailed": int64(ob.Failed),
		}
		for k, v := range more {
			s[k] = v
		}
	}
	return jsstats.Entry{ConnectionNumber: cfg.Number, Stats: s, Label: cfg.Name, IsConnected: jsstats.Bool(connected)}
}

func (c *Connection) secEvent(kind, severity, action, value, detail string) {
	c.env.SecEvents.Emit(c.origin, jssecevents.Event{
		Kind: kind, Category: "control", Severity: severity, Action: action, Source: "driver",
		Protocol: "iec61131", Role: "server", Value: value, Detail: detail,
	})
}
