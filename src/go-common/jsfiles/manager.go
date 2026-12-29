package jsfiles

import (
	"context"
	"errors"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
)

// Connection is a file enabled protocol connection of the driver.
type Connection struct {
	Number   int
	Name     string
	Settings Settings

	// Open gives the file service of the device, for one operation; release
	// is called when it ends. It returns ErrNotConnected when there is no
	// session.
	Open func(ctx context.Context) (remote Remote, release func(), err error)

	// Line is shared by the connections that cannot transfer at the same
	// time, such as the stations of a multi-drop serial line. May be nil.
	Line *sync.Mutex

	mu       sync.Mutex
	cancel   context.CancelFunc // of the running transfer
	preempt  bool
	seen     map[string]sighting // auto retrieval: files of the last scan
	saidMany map[string]bool     // folders too large for it, already reported
	nextScan time.Time
}

// Manager runs the file work of the connections of one driver instance.
type Manager struct {
	DB       *mongo.Database
	Driver   string
	Instance int
	Node     string
	// Active tells whether this node is the active one of the driver.
	Active func() bool

	// Tuning, set by the tests; zero values take the defaults.
	PollInterval time.Duration // 2 s
	MaxParallel  int           // 4 transfers per process

	conns []*Connection
	slots chan struct{}
}

const (
	lease      = 60 * time.Second
	renewEvery = 5 * time.Second
	// a command may cancel a transfer this many times before it is given up
	maxPreemptions = 3
)

// errPreempted ends a transfer that was cancelled by Interrupt.
var errPreempted = errors.New("interrupted by a command")

// Add registers a connection. Call before Run.
func (m *Manager) Add(c *Connection) { m.conns = append(m.conns, c) }

// Connections is the number of registered connections.
func (m *Manager) Connections() int { return len(m.conns) }

// Interrupt cancels the transfer running on a connection, so that a command
// can be sent; the request goes back to the queue. It tells whether a
// transfer was running that had not been interrupted yet.
func (m *Manager) Interrupt(connectionNumber int) bool {
	for _, c := range m.conns {
		if c.Number != connectionNumber {
			continue
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.cancel == nil || c.preempt {
			return false
		}
		c.preempt = true
		c.cancel()
		return true
	}
	return false
}

// Run executes requests until ctx ends. It returns at once when no connection
// has file transfer, so such a driver puts no load on the server.
func (m *Manager) Run(ctx context.Context) {
	if len(m.conns) == 0 {
		return
	}
	if m.PollInterval <= 0 {
		m.PollInterval = 2 * time.Second
	}
	if m.MaxParallel <= 0 {
		m.MaxParallel = 4
	}
	m.slots = make(chan struct{}, m.MaxParallel)

	var wg sync.WaitGroup
	for _, c := range m.conns {
		wg.Go(func() { m.connectionLoop(ctx, c) })
	}
	// pending requests of a busy connection are marked as seen, so that they
	// do not expire while they wait
	for ctx.Err() == nil {
		if m.Active() {
			m.heartbeat(ctx)
		}
		sleep(ctx, m.PollInterval)
	}
	wg.Wait()
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

func (m *Manager) requests() *mongo.Collection { return m.DB.Collection(RequestsCollection) }
func (m *Manager) records() *mongo.Collection  { return m.DB.Collection(RecordsCollection) }

func (m *Manager) queueFilter(c *Connection) bson.M {
	return bson.M{
		"protocolDriver":               m.Driver,
		"protocolDriverInstanceNumber": m.Instance,
		"protocolConnectionNumber":     c.Number,
	}
}

func (m *Manager) heartbeat(ctx context.Context) {
	numbers := make([]int, len(m.conns))
	for i, c := range m.conns {
		numbers[i] = c.Number
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err := m.requests().UpdateMany(ctx, bson.M{
		"protocolDriver":               m.Driver,
		"protocolDriverInstanceNumber": m.Instance,
		"protocolConnectionNumber":     bson.M{"$in": numbers},
		"status":                       "pending",
	}, bson.M{"$set": bson.M{"seenAt": time.Now()}})
	if err != nil {
		jslog.Log(jslog.LevelDetailed, "Files - request queue: %v", err)
	}
}

// recoverLeases puts back the requests a stopped node left running. Those that
// may have changed the device are not repeated.
func (m *Manager) recoverLeases(ctx context.Context, c *Connection) error {
	now := time.Now()
	f := m.queueFilter(c)
	f["status"] = "running"
	f["leaseUntil"] = bson.M{"$lt": now}
	f["$or"] = bson.A{
		bson.M{"type": bson.M{"$in": bson.A{"deleteSource", "send"}}},
		bson.M{"type": "retrieve", "params.deleteSource": true},
	}
	if _, err := m.requests().UpdateMany(ctx, f, bson.M{"$set": bson.M{
		"status":     "unknown",
		"finishedAt": now,
		"error":      "the driver stopped during the operation: list the folder to check",
	}}); err != nil {
		return err
	}
	delete(f, "$or")
	_, err := m.requests().UpdateMany(ctx, f,
		bson.M{"$set": bson.M{"status": "pending", "leaseUntil": nil, "seenAt": now}})
	return err
}

func (m *Manager) claim(ctx context.Context, c *Connection) (bson.M, error) {
	f := m.queueFilter(c)
	f["status"] = "pending"
	var doc bson.M
	err := m.requests().FindOneAndUpdate(ctx, f,
		bson.M{"$set": bson.M{
			"status":     "running",
			"leaseUntil": time.Now().Add(lease),
			"node":       m.Node,
		}},
		options.FindOneAndUpdate().
			SetSort(bson.D{{Key: "createdAt", Value: 1}}).
			SetReturnDocument(options.After),
	).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	return doc, err
}

func (m *Manager) connectionLoop(ctx context.Context, c *Connection) {
	saidCaps := false
	for ctx.Err() == nil {
		if !m.Active() {
			saidCaps = false
			sleep(ctx, m.PollInterval)
			continue
		}
		if !saidCaps {
			saidCaps = m.publishCapabilities(ctx, c)
		}
		if err := m.recoverLeases(ctx, c); err != nil {
			jslog.Log(jslog.LevelDetailed, "%s - Files: %v", c.Name, err)
		}
		req, err := m.claim(ctx, c)
		if err != nil {
			jslog.Log(jslog.LevelDetailed, "%s - Files: %v", c.Name, err)
		}
		if req == nil {
			if c.Settings.AutoRetrieve && !time.Now().Before(c.nextScan) {
				m.scan(ctx, c)
			}
			sleep(ctx, m.PollInterval)
			continue
		}
		m.run(ctx, c, req)
	}
}

// publishCapabilities writes what the driver can do with the device into the
// connection document, where the web server reads it.
func (m *Manager) publishCapabilities(ctx context.Context, c *Connection) bool {
	remote, release, err := c.Open(ctx)
	if err != nil {
		return false
	}
	caps := remote.Capabilities()
	release()
	_, err = m.DB.Collection(jsmongo.ProtocolConnectionsCollectionName).UpdateOne(ctx,
		bson.M{"protocolConnectionNumber": c.Number},
		bson.M{"$set": bson.M{"fileTransferState.capabilities": caps}})
	return err == nil
}

// run executes one claimed request, renewing its lease and watching for a
// cancellation or for this node going inactive.
func (m *Manager) run(ctx context.Context, c *Connection, req bson.M) {
	id := req["_id"]
	typ := jsmongo.GetString(req, "type", "")

	select {
	case m.slots <- struct{}{}:
		defer func() { <-m.slots }()
	case <-ctx.Done():
		return
	}
	if c.Line != nil {
		c.Line.Lock()
		defer c.Line.Unlock()
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	c.mu.Lock()
	c.cancel, c.preempt = cancel, false
	c.mu.Unlock()

	job := &job{m: m, c: c, req: req}
	var cancelled, standby bool
	done := make(chan struct{})
	var watcher sync.WaitGroup
	watcher.Go(func() {
		lastRenew := time.Now()
		tick := time.NewTicker(min(m.PollInterval, time.Second))
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
			}
			if !m.Active() {
				standby = true
				cancel()
				return
			}
			if time.Since(lastRenew) < min(renewEvery, m.PollInterval) {
				continue
			}
			lastRenew = time.Now()
			var cur bson.M
			err := m.requests().FindOneAndUpdate(ctx, bson.M{"_id": id},
				bson.M{"$set": bson.M{
					"leaseUntil": time.Now().Add(lease),
					"progress":   job.progress(),
				}}).Decode(&cur)
			if err == nil && jsmongo.GetBool(cur, "cancel", false) {
				cancelled = true
				cancel()
				return
			}
		}
	})

	jslog.Log(jslog.LevelBasic, "%s - Files: %s request of %s", c.Name, typ,
		jsmongo.GetString(req, "createdBy", ""))
	result, err := job.execute(runCtx)
	close(done)
	watcher.Wait()

	c.mu.Lock()
	preempted := c.preempt
	c.cancel = nil
	c.mu.Unlock()

	set := bson.M{"result": result, "progress": job.progress(), "leaseUntil": nil}
	status := "done"
	switch {
	case err == nil:
	case cancelled:
		status = "cancelled"
	case standby || ctx.Err() != nil:
		// the node that takes over starts it again; a change of the device
		// that may have happened is not repeated
		status = "pending"
		if typ == "deleteSource" || typ == "send" ||
			jsmongo.GetBool(jsmongo.GetDoc(req, "params"), "deleteSource", false) {
			status = "unknown"
		}
	case preempted:
		n := jsmongo.GetInt(req, "preemptions", 0) + 1
		set["preemptions"] = n
		status = "pending"
		err = errPreempted
		if n >= maxPreemptions {
			status = "failed"
		}
	default:
		status = "failed"
	}
	if err != nil {
		set["error"] = err.Error()
		jslog.Log(jslog.LevelBasic, "%s - Files: %s %s: %v", c.Name, typ, status, err)
	} else {
		set["error"] = ""
	}
	set["status"] = status
	if status == "pending" {
		set["seenAt"] = time.Now()
	} else {
		set["finishedAt"] = time.Now()
	}
	// the final state is stored even while the driver is stopping
	endCtx, endCancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer endCancel()
	if _, err := m.requests().UpdateOne(endCtx, bson.M{"_id": id}, bson.M{"$set": set}); err != nil {
		jslog.Log(jslog.LevelBasic, "%s - Files: %v", c.Name, err)
	}
	if preempted && status == "pending" {
		sleep(ctx, m.PollInterval) // let the command go first
	}
}
