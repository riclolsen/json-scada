/*
 * IEC 60870-5-101/104 protocol drivers for {json:scada} - client engine
 * {json:scada} - Copyright (c) 2020 - 2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * Shared engine of the IEC 101/104 client drivers: acquired-data queue and
 * MongoDB bulk writer (port of MongoUpdate.cs), command-ack write-back and
 * commands change stream (port of MongoCommands.cs).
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

package cliapp

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/riclolsen/go-iecp5/asdu"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"iec60870-5/internal/conv"
	"iec60870-5/internal/iecsec"
	"iec60870-5/internal/model"

	"github.com/riclolsen/json-scada/src/go-common/jscommands"
	"github.com/riclolsen/json-scada/src/go-common/jsconfig"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"
)

// DataBufferLimit is the acquisition buffer limit (same as the C# drivers).
const DataBufferLimit = 10000

// DataBufferWait bounds how long EnqueueValues waits for room in a full
// acquisition buffer before it discards. While MongoDB keeps up, room
// appears within milliseconds and nothing is lost: the wait holds the
// protocol handler, which slows the outstation through the link's flow
// control (the IEC 104 k window). It stays below the default IEC 104 t1
// (15 s) so that a stalled MongoDB does not get the link closed.
var DataBufferWait = 10 * time.Second

// Conn is the driver-side state of one protocol connection.
type Conn struct {
	Cfg model.ConnCfg
	// IsConnected reports whether the protocol connection is up (set by main).
	IsConnected func() bool
	// SendCmd sends one command object with cause Activation (set by main).
	SendCmd func(obj *conv.InfoObject, ca int) error
	// RawCmd, when set, fully sends a command from the queue document and
	// bypasses the default 101/104 BuildInfoObj/SBO path. Used by the IEC 103
	// client (FUN/INF general command). Returns an error to cancel.
	RawCmd func(asduNum, objAddr, commonAddr int, value float64, duration int) error
	// Sec reports the security events of the connection and keeps the
	// device's identity (stats.peerIdentity); nil only logs them.
	Sec *iecsec.Client

	mu              sync.Mutex
	lastSelected    *conv.InfoObject
	lastSelectedCa  int
	lastSelectedVal float64
	lastSelectedAt  time.Time

	// commands sent and not yet closed by their confirmation (or by their
	// termination), oldest first, for the correlation of confirmations
	pending    []pendingCmd
	pendingSeq uint64

	giAsked atomic.Bool // AskGI

	inserted   map[[2]int]bool // {CA, IOA} pairs known in realtimeData (autoCreateTags)
	lastNewKey float64

	pointKeys map[[2]int]interface{} // {CA, IOA} -> realtimeData _id (source data queue)
}

// SetLastSelected stores the execute twin of an SBO command.
func (c *Conn) SetLastSelected(obj *conv.InfoObject, ca int) {
	val, _ := conv.CommandValue(obj.Info)
	c.mu.Lock()
	c.lastSelected = obj
	c.lastSelectedCa = ca
	c.lastSelectedVal = val
	c.lastSelectedAt = time.Now()
	c.mu.Unlock()
}

// SelectPending reports whether a select is waiting for its confirmation: a
// new select-before-operate command on the connection is refused meanwhile,
// so a confirmation can only ever release the execute of its own select.
func (c *Conn) SelectPending() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastSelected != nil && time.Since(c.lastSelectedAt) <= SelectTimeout
}

// DropSelected forgets the pending execute when a negative select
// confirmation for it arrives.
func (c *Conn) DropSelected(sel conv.SelectConfirm) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if x := c.lastSelected; x != nil && x.Ioa == sel.Ioa && x.TypeID == sel.Type && c.lastSelectedCa == sel.Ca {
		c.lastSelected = nil
	}
}

// SelectTimeout is how long a sent select waits for its confirmation: a later
// one is a stale or replayed confirmation and does not trigger the execute.
const SelectTimeout = 30 * time.Second

// ClearSelected forgets the pending execute (its select was not sent).
func (c *Conn) ClearSelected() {
	c.mu.Lock()
	c.lastSelected = nil
	c.mu.Unlock()
}

// ConnectionLost forgets the pending execute and the commands awaiting
// confirmation: a new connection does not confirm them.
func (c *Conn) ConnectionLost() {
	c.mu.Lock()
	c.lastSelected = nil
	c.pending = nil
	c.mu.Unlock()
}

// TakeSelected returns the stored execute twin when the confirmed select
// matches it (common address, object address, command type and value) and is
// still within SelectTimeout, and consumes it: one select yields one execute.
func (c *Conn) TakeSelected(sel conv.SelectConfirm) *conv.InfoObject {
	c.mu.Lock()
	defer c.mu.Unlock()
	x := c.lastSelected
	if x == nil || x.Ioa != sel.Ioa || x.TypeID != sel.Type || c.lastSelectedCa != sel.Ca ||
		c.lastSelectedVal != sel.Value || time.Since(c.lastSelectedAt) > SelectTimeout {
		return nil
	}
	c.lastSelected = nil
	return x
}

// pendingCmd is a command sent to the outstation, awaiting confirmation.
type pendingCmd struct {
	seq        uint64
	id         interface{} // commandsQueue _id
	ca, ioa    int
	typ        int
	at         time.Time
	confirmed  bool // positively confirmed, waiting for its termination
	selectOnly bool // a select alone, closed by its confirmation
}

// maxPendingCmds bounds the pending commands kept per connection.
const maxPendingCmds = 1000

// AddPending records a command about to be sent, with its commandsQueue _id,
// and returns a token for RemovePending.
func (c *Conn) AddPending(id interface{}, ca, ioa, typ int) uint64 {
	return c.addPending(id, ca, ioa, typ, false)
}

// AddPendingSelect records a select sent alone (protocolSourceCommandSelectOnly).
// Only a select confirmation closes it.
func (c *Conn) AddPendingSelect(id interface{}, ca, ioa, typ int) uint64 {
	return c.addPending(id, ca, ioa, typ, true)
}

func (c *Conn) addPending(id interface{}, ca, ioa, typ int, selectOnly bool) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.prunePending(time.Now())
	if len(c.pending) >= maxPendingCmds {
		c.pending = c.pending[1:]
	}
	c.pendingSeq++
	c.pending = append(c.pending, pendingCmd{seq: c.pendingSeq, id: id, ca: ca, ioa: ioa, typ: typ, at: time.Now(), selectOnly: selectOnly})
	return c.pendingSeq
}

// RemovePending forgets a command that could not be sent.
func (c *Conn) RemovePending(token uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, p := range c.pending {
		if p.seq == token {
			c.pending = append(c.pending[:i], c.pending[i+1:]...)
			return
		}
	}
}

// prunePending drops commands older than AckWindow (mu held).
func (c *Conn) prunePending(now time.Time) {
	kept := c.pending[:0]
	for _, p := range c.pending {
		if now.Sub(p.at) <= AckWindow {
			kept = append(kept, p)
		}
	}
	c.pending = kept
}

// matchAck correlates a confirmation with the oldest sent command of the same
// common address, object address and type (any type when the confirmation
// carries none) still open, sent at most AckWindow ago. It returns the _id to
// record the confirmation on (a termination is recorded too, as actTerm: the
// IEC 104 server forwards it to its master) and false when no command matches.
func (c *Conn) matchAck(a conv.IecCmdAck) (interface{}, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.prunePending(time.Now())
	findSel := func(confirmed, selectOnly bool) int {
		for i, p := range c.pending {
			if p.confirmed == confirmed && p.selectOnly == selectOnly && p.ca == a.CommonAddress && p.ioa == a.ObjectAddress &&
				(a.TypeID == 0 || p.typ == a.TypeID) {
				return i
			}
		}
		return -1
	}
	find := func(confirmed bool) int { return findSel(confirmed, false) }
	remove := func(i int) { c.pending = append(c.pending[:i], c.pending[i+1:]...) }
	if a.Select {
		// a select confirmation closes a select sent alone; a negative one
		// also closes a select-before-operate command of the client
		i := findSel(false, true)
		if i < 0 && !a.Ack {
			i = find(false)
		}
		if i < 0 {
			return nil, false
		}
		id := c.pending[i].id
		remove(i)
		return id, true
	}
	if a.Term {
		if i := find(true); i >= 0 {
			id := c.pending[i].id
			remove(i)
			return id, true
		}
		// termination without a confirmation: it decides
		if i := find(false); i >= 0 {
			id := c.pending[i].id
			remove(i)
			return id, true
		}
		return nil, false
	}
	i := find(false)
	if i < 0 {
		return nil, false
	}
	id := c.pending[i].id
	if a.Ack {
		c.pending[i].confirmed = true // closed by its termination or by age
	} else {
		remove(i)
	}
	return id, true
}

// Engine is the shared client-driver engine.
type Engine struct {
	Cfg            jsconfig.Config
	DriverName     string
	InstanceNumber int
	Conns          []*Conn
	// Active reports whether this node runs the protocol. The drivers' link
	// supervisors close the connections on an inactive node; command
	// execution also gates on it, for a command arriving during the switch.
	Active func() bool

	dataQ chan conv.IecValue
	ackQ  chan conv.IecCmdAck

	// dataStalled is set when the buffer stayed full for DataBufferWait;
	// values are then discarded at once until room appears. dataDiscarded
	// counts the values discarded in the current stall.
	dataStalled   atomic.Bool
	dataDiscarded atomic.Int64

	// carry holds a batch whose write failed on a broken connection, to be
	// written first after reconnecting (writer goroutine only)
	carry []conv.IecValue
	// carryAcks holds confirmations not yet written (writer goroutine only)
	carryAcks []conv.IecCmdAck

	// sourceQueue inserts values into sourceDataQueue (EXPERIMENTAL, see
	// sourcequeue.go); pointsLoadedAt is the last address map load
	sourceQueue    bool
	mongoWriters   int // parallel realtimeData bulk writes, sharded by point (SetMongoWriters)
	pointsLoadedAt time.Time

	scanGate   jsscan.Gate[scanPoint, conv.IecValue] // suppressed points (scangate.go)
	scanLoader jsscan.Loader
}

// New creates the engine.
func New(cfg jsconfig.Config, driverName string, instanceNumber int, active func() bool) *Engine {
	e := &Engine{
		Cfg:            cfg,
		DriverName:     driverName,
		InstanceNumber: instanceNumber,
		Active:         active,
		dataQ:          make(chan conv.IecValue, DataBufferLimit),
		ackQ:           make(chan conv.IecCmdAck, 1000),
	}
	e.scanGate.Returned = e.scanReturned
	return e
}

// LinkStats is the stats document of a 101/103 connection: the link layer
// state, and the device's identity when peerIdentification is on.
func LinkStats(c *Conn, nodeName, state string, linkActive bool) bson.M {
	st := bson.M{"nodeName": nodeName, "timeTag": time.Now(), "linkLayerState": state, "isConnected": linkActive}
	if id := c.Sec.PeerIdentity(); id != nil {
		st["peerIdentity"] = id
	}
	return st
}

// FindConn returns the connection with the given protocolConnectionNumber.
func (e *Engine) FindConn(connNumber int) *Conn {
	for _, c := range e.Conns {
		if int(c.Cfg.ProtocolConnectionNumber) == connNumber {
			return c
		}
	}
	return nil
}

// EnqueueValues enqueues acquired values. When the buffer is full it waits
// for room (see DataBufferWait), so a burst larger than the buffer, such as
// the general interrogation of a large outstation, is not lost. Only when
// the buffer stays full for DataBufferWait (MongoDB stalled) are values
// discarded, at once from then on, until the writer frees room again.
// Values of suppressed points may be held first (scangate.go).
func (e *Engine) EnqueueValues(vals []conv.IecValue) {
	for _, v := range vals {
		if e.scanPass(v) {
			e.enqueueValue(v)
		}
	}
}

func (e *Engine) enqueueValue(v conv.IecValue) {
	select {
	case e.dataQ <- v:
		e.dataRoom()
		return
	default:
	}
	if !e.dataStalled.Load() {
		t := time.NewTimer(DataBufferWait)
		select {
		case e.dataQ <- v:
			t.Stop()
			return
		case <-t.C:
			e.dataStalled.Store(true)
			jslog.Log(jslog.LevelBasic, "Data buffer full for %v (MongoDB not keeping up): discarding values", DataBufferWait)
		}
	}
	e.dataDiscarded.Add(1)
}

// dataRoom ends a stall once a value fits in the buffer again.
func (e *Engine) dataRoom() {
	if e.dataStalled.Load() && e.dataStalled.CompareAndSwap(true, false) {
		jslog.Log(jslog.LevelBasic, "Data buffer has room again: %d values were discarded", e.dataDiscarded.Swap(0))
	}
}

// isActive reports whether this node runs the protocol (true without a
// redundancy controller).
func (e *Engine) isActive() bool { return e.Active == nil || e.Active() }

// EnqueueAcks correlates command confirmations with the commands sent (see
// matchAck) and enqueues them for writing on their commandsQueue entry. A
// confirmation that matches no command sent is logged and dropped.
func (e *Engine) EnqueueAcks(acks []conv.IecCmdAck) {
	for _, a := range acks {
		if a.ID == nil {
			c := e.FindConn(a.ConnNumber)
			if c == nil {
				continue
			}
			id, ok := c.matchAck(a)
			if !ok {
				jslog.Log(jslog.LevelBasic, "%s - Confirmation of CA %d OA %d TI %d matches no command sent, ignored",
					c.Cfg.Name, a.CommonAddress, a.ObjectAddress, a.TypeID)
				continue
			}
			a.ID = id
		}
		select {
		case e.ackQ <- a:
		default:
			jslog.Log(jslog.LevelBasic, "Command ack queue full, discarding")
		}
	}
}

// PreloadInsertedAddresses loads existing {CA, IOA} pairs from realtimeData
// for autoCreateTags connections, so restarts never re-create tags.
func (e *Engine) PreloadInsertedAddresses(db *mongo.Database) {
	colRt := db.Collection(jsmongo.RealtimeDataCollectionName)
	for _, c := range e.Conns {
		c.inserted = map[[2]int]bool{}
		if !c.Cfg.AutoCreateTags {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		cur, err := colRt.Find(ctx,
			bson.M{"protocolSourceConnectionNumber": c.Cfg.ProtocolConnectionNumber},
			options.Find().SetProjection(bson.M{
				"protocolSourceCommonAddress": 1,
				"protocolSourceObjectAddress": 1,
			}))
		if err != nil {
			cancel()
			jslog.Log(jslog.LevelBasic, "%s", c.Cfg.Name+" - Error preloading tags: "+err.Error())
			continue
		}
		count := 0
		for cur.Next(ctx) {
			var doc bson.M
			if cur.Decode(&doc) == nil {
				ca := int(jsmongo.GetU32(doc, "protocolSourceCommonAddress", 0))
				ioa := int(jsmongo.GetU32(doc, "protocolSourceObjectAddress", 0))
				c.inserted[[2]int{ca, ioa}] = true
				count++
			}
		}
		cur.Close(ctx)
		cancel()
		jslog.Log(jslog.LevelBasic, "%s - Found %d tags in database.", c.Cfg.Name, count)
	}
}

// InvalidateConnPoints marks all points of a connection invalid
// (called on connection loss, port of the C# ConnectionHandler CLOSED case).
func (e *Engine) InvalidateConnPoints(connNumber int) {
	e.dropHeld(connNumber)
	if !e.isActive() {
		// a standby node closes its links on purpose: the active node
		// owns the points
		return
	}
	client, db, err := jsmongo.ConnectAndPing(e.Cfg)
	if err != nil {
		jslog.Log(jslog.LevelBasic, "%s", "Error connecting to MongoDB to invalidate points: "+err.Error())
		return
	}
	defer client.Disconnect(context.Background())
	jslog.Log(jslog.LevelBasic, "Invalidating points on connection %d", connNumber)
	invalidatePoints(db, connNumber, linkLossReadTimeout)
}

// linkLossReadTimeout bounds how long the historian records may hold back the
// invalidation of the points of a lost link.
const linkLossReadTimeout = 10 * time.Second

// invalidatePoints invalidates the points of a lost link and records the loss
// in the historian. Each step has its own deadline: a slow or failing
// historian must not leave the points valid.
func invalidatePoints(db *mongo.Database, connNumber int, readTimeout time.Duration) {
	now := time.Now()
	// the points still valid get a record in the MongoDB historian, so a replay
	// (Time Machine) shows the link loss on them and not only on the connection status.
	// They are read first: afterwards none is valid.
	readCtx, readCancel := context.WithTimeout(context.Background(), readTimeout)
	lost := linkLossHistory(readCtx, db.Collection(jsmongo.RealtimeDataCollectionName), connNumber, now)
	readCancel()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rtData := db.Collection(jsmongo.RealtimeDataCollectionName)
	_, err := rtData.UpdateMany(ctx,
		bson.M{"protocolSourceConnectionNumber": connNumber, "substituted": bson.M{"$ne": true}},
		// every point of a lost link is sent as not topical,
		// also one already invalid for another reason; the next value from the source clears it
		bson.M{"$set": bson.M{"invalid": true, "notTopicalAtSource": true, "timeTag": now}})
	if err != nil {
		jslog.Log(jslog.LevelBasic, "%s", "Error invalidating points: "+err.Error())
		return
	}
	// the operator's value of a substituted point stays valid; the loss is kept
	// in its source data, restored when the substitution ends
	if _, err := rtData.UpdateMany(ctx,
		bson.M{"protocolSourceConnectionNumber": connNumber, "substituted": true, "sourceDataUpdate": bson.M{"$type": "object"}},
		bson.M{"$set": bson.M{"sourceDataUpdate.invalidAtSource": true, "sourceDataUpdate.notTopicalAtSource": true}}); err != nil {
		jslog.Log(jslog.LevelBasic, "%s", "Error invalidating the source of substituted points: "+err.Error())
	}
	if len(lost) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if _, err := db.Collection(HistCollectionName).InsertMany(ctx, lost, options.InsertMany().SetOrdered(false)); err != nil {
			jslog.Log(jslog.LevelBasic, "%s", "Error recording the link loss in the historian: "+err.Error())
		} else {
			jslog.Log(jslog.LevelBasic, "Link loss recorded in the historian for %d points of connection %d", len(lost), connNumber)
		}
	}
}

// HistCollectionName is the MongoDB historian (time series) of JSON-SCADA.
const HistCollectionName = "hist"

// linkLossHistory builds the historian records of a link loss: one per point of the
// connection that is still valid, with its last value (and state text for a digital),
// marked invalid. Points left out of the historian (historianPeriod < 0) and json points
// get none, as in the data processor.
func linkLossHistory(ctx context.Context, rt *mongo.Collection, connNumber int, now time.Time) []any {
	cur, err := rt.Find(ctx,
		bson.M{"protocolSourceConnectionNumber": connNumber, "invalid": bson.M{"$ne": true}},
		options.Find().SetProjection(bson.M{"tag": 1, "type": 1, "value": 1, "valueString": 1, "historianPeriod": 1}))
	if err != nil {
		jslog.Log(jslog.LevelBasic, "%s", "Error reading points for the historian: "+err.Error())
		return nil
	}
	var docs []bson.M
	if err := cur.All(ctx, &docs); err != nil {
		jslog.Log(jslog.LevelBasic, "%s", "Error reading points for the historian: "+err.Error())
		return nil
	}
	return linkLossRecords(docs, now)
}

// linkLossRecords turns realtimeData documents into historian records of a link loss.
func linkLossRecords(docs []bson.M, now time.Time) []any {
	out := make([]any, 0, len(docs))
	for _, d := range docs {
		tag, _ := d["tag"].(string)
		if tag == "" || numberOf(d["historianPeriod"]) < 0 {
			continue
		}
		typ, _ := d["type"].(string)
		rec := bson.M{"tag": tag, "timeTag": now, "invalid": true, "cot": "linkLost"}
		switch typ {
		case "json":
			continue
		case "string":
			rec["value"] = d["valueString"]
		default:
			rec["value"] = d["value"]
			if s, ok := d["valueString"].(string); ok && typ == "digital" {
				rec["valueString"] = s
			}
		}
		out = append(out, rec)
	}
	return out
}

func numberOf(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int32:
		return float64(n)
	case int64:
		return float64(n)
	case int:
		return float64(n)
	}
	return 0
}

func formatValue(v float64) string {
	return strconv.FormatFloat(v, 'G', -1, 64)
}

// sourceDataUpdateDoc builds the $set update for one acquired value
// (field-for-field port of MongoUpdate.cs).
func (e *Engine) sourceDataUpdateDoc(iv conv.IecValue) bson.M {
	var bsontt interface{} = nil
	if iv.HasSourceTimestamp {
		bsontt = iv.SourceTimestamp
	}
	asduStr := iv.AsduStr
	if asduStr == "" {
		asduStr = conv.AsduName(iv.Asdu)
	}
	return bson.M{
		"$set": bson.M{
			"sourceDataUpdate": bson.M{
				"valueAtSource":               iv.Value,
				"valueStringAtSource":         formatValue(iv.Value),
				"asduAtSource":                asduStr,
				"causeOfTransmissionAtSource": strconv.Itoa(iv.Cot),
				"timeTagAtSource":             bsontt,
				"timeTagAtSourceOk":           iv.TimestampOk,
				"timeTag":                     iv.ServerTimestamp,
				"notTopicalAtSource":          iv.Quality.NonTopical,
				"invalidAtSource":             iv.Quality.Invalid,
				"overflowAtSource":            iv.Quality.Overflow,
				"blockedAtSource":             iv.Quality.Blocked,
				"substitutedAtSource":         iv.Quality.Substituted,
				"originator":                  e.DriverName + "|" + strconv.Itoa(iv.ConnNumber),
			},
		},
	}
}

// writerIdlePing is how long the writer may stay without traffic before it
// checks the database connection. A failed write also forces a reconnect.
const writerIdlePing = 5 * time.Second

// writerMaxBatch is the largest number of values sent in one bulk write.
const writerMaxBatch = 5000

// RunMongoWriter dequeues acquired data and command acks, updating MongoDB
// (port of MongoUpdate.cs ProcessMongo). Runs forever; call as goroutine.
//
// The writer blocks on its queues rather than polling them, so a value is
// written as soon as it is decoded. Values that arrive while a bulk write is
// in flight are batched into the next one.
func (e *Engine) RunMongoWriter() {
	for {
		func() {
			defer func() {
				if r := recover(); r != nil {
					jslog.Log(jslog.LevelBasic, "Mongo writer - panic recovered: %v", r)
				}
			}()
			client, db, err := jsmongo.ConnectAndPing(e.Cfg)
			if err != nil {
				jslog.Log(jslog.LevelBasic, "%s", "Exception Mongo: "+err.Error())
				time.Sleep(3 * time.Second)
				return
			}
			defer client.Disconnect(context.Background())
			collection := db.Collection(jsmongo.RealtimeDataCollectionName)
			collectionCmd := db.Collection(jsmongo.CommandsQueueCollectionName)
			collectionQueue := db.Collection(SourceDataQueueCollectionName)
			if e.sourceQueue {
				ensureSourceDataQueue(db)
				e.loadPointKeys(collection)
			}

			idle := time.NewTicker(writerIdlePing)
			defer idle.Stop()

			for {
				// confirmations left over by a failed write go first
				if !e.flushAcks(collectionCmd) {
					time.Sleep(3 * time.Second)
					return // reconnect
				}
				// a batch left over by a failed write goes first
				pending := e.carry
				e.carry = nil
				if len(pending) == 0 {
					select {
					case ia := <-e.ackQ:
						e.carryAcks = append(e.carryAcks, ia)
						continue // written at the top of the loop
					case iv := <-e.dataQ:
						pending = append(pending, iv)
					case <-idle.C:
						if !jsmongo.PingOK(client) {
							jslog.Log(jslog.LevelBasic, "Error on MongoDB connection")
							time.Sleep(3 * time.Second)
							return // reconnect
						}
						continue
					}
				}

				// command acks that are already waiting
			ackLoop:
				for {
					select {
					case ia := <-e.ackQ:
						e.carryAcks = append(e.carryAcks, ia)
					default:
						break ackLoop
					}
				}
				if !e.flushAcks(collectionCmd) {
					e.carry = pending
					time.Sleep(3 * time.Second)
					return // reconnect
				}

				// acquired values that are already waiting
			dataLoop:
				for len(pending) < writerMaxBatch {
					select {
					case iv := <-e.dataQ:
						pending = append(pending, iv)
					default:
						break dataLoop
					}
				}
				if len(pending) == 0 {
					continue
				}
				if !e.isActive() {
					// demoted to standby: what is still buffered is older
					// than what the active node writes now
					jslog.Log(jslog.LevelBasic, "Standby: discarding %d buffered values", len(pending))
					continue
				}

				rest := pending
				if e.sourceQueue {
					var queued []interface{}
					queued, rest = e.splitQueued(collection, pending)
					if len(queued) > 0 {
						jslog.Log(jslog.LevelDetailed, "MongoDB - Queue insert %d", len(queued))
						ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
						// ordered: the oplog keeps the acquisition order of each point
						_, err := collectionQueue.InsertMany(ctx, queued, options.InsertMany().SetOrdered(true))
						cancel()
						if err != nil {
							jslog.Log(jslog.LevelBasic, "%s", "Exception Mongo: "+err.Error()+" (batch kept for retry)")
							e.carry = pending
							time.Sleep(3 * time.Second)
							return // reconnect
						}
					}
					if len(rest) == 0 {
						idle.Reset(writerIdlePing)
						continue
					}
				}

				// one bulk write per shard of points (one shard unless
				// JS_IEC104_MONGO_WRITERS asks for more), split in rounds
				// that update a point at most once each, run in order
				var shards [][][]mongo.WriteModel
				var inserts []pendingInsert
				for _, group := range e.shardValues(rest) {
					var rounds [][]mongo.WriteModel
					for _, round := range pointRounds(group) {
						w, ins := e.buildWrites(collection, round)
						if len(w) > 0 {
							rounds = append(rounds, w)
						}
						inserts = append(inserts, ins...)
					}
					if len(rounds) > 0 {
						shards = append(shards, rounds)
					}
				}

				// Flush inserts before updates so the update filter finds the new docs
				if len(inserts) > 0 {
					if !e.insertTags(collection, inserts) {
						e.carry = rest
						time.Sleep(3 * time.Second)
						return // reconnect
					}
				}

				if !e.writeShards(collection, shards) {
					e.carry = rest
					time.Sleep(3 * time.Second)
					return // reconnect
				}
				idle.Reset(writerIdlePing)
			}
		}()
	}
}

// shardValues splits a batch into the writer shards: all values of a point
// (connection, common address, object address) go to the same shard, in
// their acquisition order. One shard unless SetMongoWriters asked for more.
func (e *Engine) shardValues(vals []conv.IecValue) [][]conv.IecValue {
	n := e.mongoWriters
	if n <= 1 {
		return [][]conv.IecValue{vals}
	}
	groups := make([][]conv.IecValue, n)
	for _, v := range vals {
		h := (uint64(v.ConnNumber)*31+uint64(v.CommonAddress))*1000003 + uint64(v.Address)
		i := h % uint64(n)
		groups[i] = append(groups[i], v)
	}
	return groups
}

// pointRounds splits values into rounds in which each point (connection,
// common address, object address) appears at most once, keeping the order:
// the n-th value of a point goes to round n. An unordered bulk write does
// not guarantee the order of its operations, so the updates of one point
// must not share one.
func pointRounds(vals []conv.IecValue) [][]conv.IecValue {
	var rounds [][]conv.IecValue
	seen := make(map[[3]int]int, len(vals))
	for _, v := range vals {
		k := [3]int{v.ConnNumber, v.CommonAddress, v.Address}
		n := seen[k]
		seen[k] = n + 1
		if n == len(rounds) {
			rounds = append(rounds, nil)
		}
		rounds[n] = append(rounds[n], v)
	}
	return rounds
}

// writeShards runs the shards in parallel, each one's rounds one after the
// other as unordered bulk writes, and waits for all of them, so a point's
// next batch is only written after this one. Returns false on a connection
// level error (the batch is retried).
func (e *Engine) writeShards(collection *mongo.Collection, shards [][][]mongo.WriteModel) bool {
	errs := make([]error, len(shards))
	var wg sync.WaitGroup
	for i, rounds := range shards {
		wg.Add(1)
		go func(i int, rounds [][]mongo.WriteModel) {
			defer wg.Done()
			for _, writes := range rounds {
				jslog.Log(jslog.LevelDetailed, "MongoDB - Bulk write %d", len(writes))
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				_, err := collection.BulkWrite(ctx, writes, options.BulkWrite().SetOrdered(false))
				cancel()
				if err == nil {
					continue
				}
				var bwe mongo.BulkWriteException
				if errors.As(err, &bwe) && bwe.WriteConcernError == nil {
					// per-document errors: the server took the round,
					// writing it again would fail the same way
					jslog.Log(jslog.LevelBasic, "%s", "Exception Mongo: "+err.Error())
					continue
				}
				errs[i] = err
				return
			}
		}(i, rounds)
	}
	wg.Wait()
	ok := true
	for _, err := range errs {
		if err != nil {
			jslog.Log(jslog.LevelBasic, "%s", "Exception Mongo: "+err.Error()+" (batch kept for retry)")
			ok = false
		}
	}
	return ok
}

// SetMongoWriters sets how many bulk writes of realtimeData updates run in
// parallel (JS_IEC104_MONGO_WRITERS); values below 1 mean 1.
func (e *Engine) SetMongoWriters(n int) {
	if n < 1 {
		n = 1
	}
	e.mongoWriters = n
}

// pendingInsert is a new tag document for autoCreateTags, with the
// connection and address it was created for.
type pendingInsert struct {
	conn *Conn
	key  [2]int
	doc  bson.D
}

// insertTags inserts new auto-created tags. A tag that could not be
// inserted is forgotten, so the next value for its address tries again. A
// duplicate tag name means the tag exists already; a duplicate _id means the
// allocated key was taken, so the connection's key is looked up again.
// Returns false on a connection-level error (everything is retried).
func (e *Engine) insertTags(collection *mongo.Collection, inserts []pendingInsert) bool {
	docs := make([]interface{}, len(inserts))
	for i, in := range inserts {
		docs[i] = in.doc
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	_, err := collection.InsertMany(ctx, docs, options.InsertMany().SetOrdered(false))
	cancel()
	if err == nil {
		return true
	}
	var bwe mongo.BulkWriteException
	if !errors.As(err, &bwe) || bwe.WriteConcernError != nil {
		jslog.Log(jslog.LevelBasic, "%s", "Mongo - InsertMany error: "+err.Error())
		for _, in := range inserts {
			delete(in.conn.inserted, in.key)
		}
		return false
	}
	for _, we := range bwe.WriteErrors {
		if we.Index < 0 || we.Index >= len(inserts) {
			continue
		}
		in := inserts[we.Index]
		if we.Code == 11000 && !strings.Contains(we.Message, "_id_") {
			// tag already there (redundancy failover): fine
			jslog.Log(jslog.LevelDetailed, "%s", "Mongo - InsertMany duplicate tag: "+we.Message)
			continue
		}
		if we.Code == 11000 {
			in.conn.lastNewKey = 0 // key taken: look up the highest again
		}
		delete(in.conn.inserted, in.key)
		jslog.Log(jslog.LevelBasic, "%s - Error inserting new tag %d;%d (will retry): %s",
			in.conn.Cfg.Name, in.key[0], in.key[1], we.Message)
	}
	return true
}

// AckWindow is how long a command sent waits for its confirmation (and a
// confirmed one for its termination): a later confirmation matches nothing.
const AckWindow = 2 * time.Minute

// writeAck records a correlated command confirmation on its commandsQueue
// entry (see EnqueueAcks). A termination is recorded as actTerm (true when
// positive); one that comes without a confirmation also decides the ack.
func (e *Engine) writeAck(collectionCmd *mongo.Collection, ia conv.IecCmdAck) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if ia.Term {
		if _, err := collectionCmd.UpdateOne(ctx, bson.M{"_id": ia.ID},
			bson.M{"$set": bson.M{"actTerm": ia.Ack, "actTermTimeTag": ia.AckTimeTag}}); err != nil {
			return err
		}
		_, err := collectionCmd.UpdateOne(ctx, bson.M{"_id": ia.ID, "ack": bson.M{"$exists": false}},
			bson.M{"$set": bson.M{"ack": ia.Ack, "ackTimeTag": ia.AckTimeTag}})
		return err
	}
	_, err := collectionCmd.UpdateOne(ctx, bson.M{"_id": ia.ID},
		bson.M{"$set": bson.M{"ack": ia.Ack, "ackTimeTag": ia.AckTimeTag}})
	return err
}

// flushAcks writes the confirmations waiting in carryAcks, in order. On a
// database error the rest is kept for after the reconnection and false is
// returned.
func (e *Engine) flushAcks(collectionCmd *mongo.Collection) bool {
	for len(e.carryAcks) > 0 {
		if err := e.writeAck(collectionCmd, e.carryAcks[0]); err != nil {
			jslog.Log(jslog.LevelBasic, "Exception Mongo writing a command ack: %s (kept for retry)", err.Error())
			return false
		}
		e.carryAcks = e.carryAcks[1:]
	}
	e.carryAcks = nil
	return true
}

// ChaseSelects reacts to the select confirmations of a decoded ASDU: a
// positive one that matches the pending select sends its execute twin with
// send (a failure records a negative acknowledgement), a negative one drops
// the pending execute (its acknowledgement comes with the decoded acks).
func (e *Engine) ChaseSelects(c *Conn, res conv.DecodeResult, send func(exec *conv.InfoObject, ca int) error) {
	for _, sel := range res.SelectsRefused {
		c.DropSelected(sel)
	}
	for _, sel := range res.Selects {
		exec := c.TakeSelected(sel)
		if exec == nil {
			// the confirmation of a select sent alone is its ack (EnqueueAcks
			// logs it when it matches no select either)
			e.EnqueueAcks([]conv.IecCmdAck{{
				Ack:           true,
				Select:        true,
				ConnNumber:    int(c.Cfg.ProtocolConnectionNumber),
				CommonAddress: sel.Ca,
				ObjectAddress: sel.Ioa,
				TypeID:        int(sel.Type),
				AckTimeTag:    time.Now(),
			}})
			continue
		}
		if err := send(exec, sel.Ca); err != nil {
			jslog.Log(jslog.LevelBasic, "%s - Error sending execute after select: %s", c.Cfg.Name, err.Error())
			e.EnqueueAcks([]conv.IecCmdAck{{
				Ack:           false,
				ConnNumber:    int(c.Cfg.ProtocolConnectionNumber),
				CommonAddress: sel.Ca,
				ObjectAddress: sel.Ioa,
				TypeID:        int(sel.Type),
				AckTimeTag:    time.Now(),
			}})
			continue
		}
		jslog.Log(jslog.LevelDetailed, "%s - Sending command execute after select confirmed, Object Address %d",
			c.Cfg.Name, sel.Ioa)
	}
}

// buildWrites turns acquired values into realtimeData updates, plus the tag
// documents to insert first for new addresses on autoCreateTags connections.
func (e *Engine) buildWrites(collection *mongo.Collection, vals []conv.IecValue) ([]mongo.WriteModel, []pendingInsert) {
	writes := make([]mongo.WriteModel, 0, len(vals))
	var inserts []pendingInsert
	detailed := jslog.Level() >= jslog.LevelDetailed
	for _, iv := range vals {
		// Auto-create a new tag document on first value for a new {CA, IOA} pair
		srv := e.FindConn(iv.ConnNumber)
		if srv != nil && srv.Cfg.AutoCreateTags {
			key := [2]int{iv.CommonAddress, iv.Address}
			if !srv.inserted[key] {
				srv.inserted[key] = true
				newID := GetNextAutoKey(srv, collection)
				inserts = append(inserts, pendingInsert{conn: srv, key: key,
					doc: NewRealtimeTagDoc(iv, srv.Cfg.Name, newID)})
				jslog.Log(jslog.LevelBasic, "%s - INSERT NEW TAG: %s;%d;%d",
					srv.Cfg.Name, srv.Cfg.Name, iv.CommonAddress, iv.Address)
			}
		}
		// addresses are matched as number or string (they may be
		// configured with either representation)
		filter := bson.M{
			"protocolSourceConnectionNumber": iv.ConnNumber,
			"protocolSourceCommonAddress":    jsmongo.AddrMatch(iv.CommonAddress),
			"protocolSourceObjectAddress":    jsmongo.AddrMatch(iv.Address),
		}
		if detailed {
			jslog.Log(jslog.LevelDetailed, "MongoDB - ADD %d %s", iv.Address, formatValue(iv.Value))
		}
		writes = append(writes, mongo.NewUpdateOneModel().
			SetFilter(filter).SetUpdate(e.sourceDataUpdateDoc(iv)))
	}
	return writes, inserts
}

// RunCommandsStream watches commandsQueue inserts via change stream and
// forwards valid commands to the RTU (port of MongoCommands.cs).
func (e *Engine) RunCommandsStream() {
	for {
		func() {
			defer func() {
				if r := recover(); r != nil {
					jslog.Log(jslog.LevelBasic, "MongoDB CMD CS - panic recovered: %v", r)
				}
			}()
			client, db, err := jsmongo.ConnectAndPing(e.Cfg)
			if err != nil {
				jslog.Log(jslog.LevelBasic, "%s", "Exception MongoCmd: "+err.Error())
				time.Sleep(3 * time.Second)
				return
			}
			defer client.Disconnect(context.Background())
			collection := db.Collection(jsmongo.CommandsQueueCollectionName)

			jslog.Log(jslog.LevelBasic, "MongoDB CMD CS - Start listening for commands via changestream...")
			pipeline := jscommands.InsertOnlyPipeline()
			ctx := context.Background()
			stream, err := collection.Watch(ctx, pipeline)
			if err != nil {
				jslog.Log(jslog.LevelBasic, "%s", "Exception MongoCmd: "+err.Error())
				time.Sleep(3 * time.Second)
				return
			}
			defer stream.Close(ctx)

			for stream.Next(ctx) {
				var change struct {
					OperationType string `bson:"operationType"`
					FullDocument  bson.M `bson:"fullDocument"`
				}
				if err := stream.Decode(&change); err != nil || change.OperationType != "insert" {
					continue
				}
				if !e.Active() {
					continue
				}
				e.processCommand(collection, change.FullDocument)
			}
			if err := stream.Err(); err != nil {
				jslog.Log(jslog.LevelBasic, "%s", "Exception MongoCmd: "+err.Error())
			}
			time.Sleep(3 * time.Second)
		}()
	}
}

func (e *Engine) processCommand(collection *mongo.Collection, doc bson.M) {
	connNumber := int(jsmongo.GetDouble(doc, "protocolSourceConnectionNumber", 0))
	objAddr := int(jsmongo.GetU32(doc, "protocolSourceObjectAddress", 0))
	commonAddr := int(jsmongo.GetU32(doc, "protocolSourceCommonAddress", 0))
	asduNum := int(jsmongo.GetU32(doc, "protocolSourceASDU", 0))
	duration := int(jsmongo.GetDouble(doc, "protocolSourceCommandDuration", 0))
	useSbo := jsmongo.GetBool(doc, "protocolSourceCommandUseSBO", false)
	// a select from the IEC 101/104 server's master, sent alone; the
	// master's execute follows as a separate command without select
	selectOnly := jsmongo.GetBool(doc, "protocolSourceCommandSelectOnly", false)
	value := jsmongo.GetDouble(doc, "value", 0)
	timeTag := jsmongo.GetTime(doc, "timeTag")
	id := doc["_id"]

	setResult := func(field string, val interface{}) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = collection.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": bson.M{field: val}})
	}

	jslog.Log(jslog.LevelBasic, "MongoDB CMD CS - Looking for connection %d...", connNumber)
	srv := e.FindConn(connNumber)
	if srv == nil {
		jslog.Log(jslog.LevelBasic, "MongoDB CMD CS - %d OA %d value %s Connection Not Found",
			connNumber, objAddr, formatValue(value))
		return
	}

	if !(srv.IsConnected != nil && srv.IsConnected() && srv.Cfg.CommandsEnabledVal()) {
		reason := "not connected"
		if !srv.Cfg.CommandsEnabledVal() {
			reason = "commands disabled"
		}
		jslog.Log(jslog.LevelBasic, "MongoDB CMD CS - %s OA %d value %s %s",
			srv.Cfg.Name, objAddr, formatValue(value), reason)
		setResult("cancelReason", reason)
		if !srv.Cfg.CommandsEnabledVal() {
			srv.Sec.Refused(doc, reason, asduNum, commonAddr, objAddr)
		}
		return
	}
	rt := collection.Database().Collection(jsmongo.RealtimeDataCollectionName)

	// IEC 103 (and any driver that sets RawCmd) builds and sends the command
	// itself; the connected/enabled/expiry checks above and below still apply.
	if srv.RawCmd != nil {
		if time.Since(timeTag) >= jscommands.DefaultExpiry {
			jslog.Log(jslog.LevelBasic, "MongoDB CMD CS - %s OA %d value %s Expired",
				srv.Cfg.Name, objAddr, formatValue(value))
			setResult("cancelReason", "expired")
			srv.Sec.Stale(doc, timeTag, asduNum, commonAddr, objAddr)
			return
		}
		srv.Sec.Command(rt, doc, value, true, asduNum, commonAddr, objAddr) // IEC 103 general command: ON/OFF
		token := srv.AddPending(id, commonAddr, objAddr, asduNum)
		if err := srv.RawCmd(asduNum, objAddr, commonAddr, value, duration); err != nil {
			srv.RemovePending(token)
			jslog.Log(jslog.LevelBasic, "MongoDB CMD CS - %s - Error sending command: %s", srv.Cfg.Name, err.Error())
			setResult("cancelReason", "not connected")
			return
		}
		jslog.Log(jslog.LevelBasic, "MongoDB CMD CS - %s - TI %d OA %d Delivered", srv.Cfg.Name, asduNum, objAddr)
		setResult("delivered", true)
		return
	}

	sc := conv.BuildInfoObj(asduNum, objAddr, value, useSbo, duration, conv.Quality{}, nil, 1, 0, false)
	if sc == nil {
		jslog.Log(jslog.LevelBasic, "MongoDB CMD CS - %s OA %d value %s ASDU Not Implemented",
			srv.Cfg.Name, objAddr, formatValue(value))
		setResult("cancelReason", "asdu not implemented")
		srv.Sec.Refused(doc, "type not implemented by the driver", asduNum, commonAddr, objAddr)
		return
	}

	// Expiry check. Note: uses total elapsed time; the C# driver used the
	// seconds *component* of the timespan, which could accept stale commands.
	if time.Since(timeTag) >= jscommands.DefaultExpiry {
		jslog.Log(jslog.LevelBasic, "MongoDB CMD CS - %s OA %d value %s Expired",
			srv.Cfg.Name, objAddr, formatValue(value))
		setResult("cancelReason", "expired")
		srv.Sec.Stale(doc, timeTag, asduNum, commonAddr, objAddr)
		return
	}
	switch asdu.TypeID(asduNum) {
	case asdu.C_SC_NA_1, asdu.C_SC_TA_1, asdu.C_DC_NA_1, asdu.C_DC_TA_1:
		srv.Sec.Command(rt, doc, value, true, asduNum, commonAddr, objAddr)
	default:
		srv.Sec.Command(rt, doc, value, false, asduNum, commonAddr, objAddr)
	}

	if selectOnly {
		sel := conv.BuildInfoObj(asduNum, objAddr, value, true, duration, conv.Quality{}, nil, 1, 0, false)
		token := srv.AddPendingSelect(id, commonAddr, objAddr, asduNum)
		if err := srv.SendCmd(sel, commonAddr); err != nil {
			srv.RemovePending(token)
			jslog.Log(jslog.LevelBasic, "MongoDB CMD CS - %s - Error sending select: %s", srv.Cfg.Name, err.Error())
			setResult("cancelReason", "not connected")
			return
		}
		jslog.Log(jslog.LevelBasic, "MongoDB CMD CS - %s - TI %d OA %d Select delivered", srv.Cfg.Name, asduNum, objAddr)
		setResult("delivered", true)
		return
	}
	if useSbo {
		if srv.SelectPending() {
			// one select at a time per connection: its confirmation must
			// release its own execute only
			jslog.Log(jslog.LevelBasic, "MongoDB CMD CS - %s OA %d value %s refused: another select is pending",
				srv.Cfg.Name, objAddr, formatValue(value))
			setResult("cancelReason", "select pending")
			return
		}
		// store the execute twin, to be sent when the select is confirmed
		exec := conv.BuildInfoObj(asduNum, objAddr, value, false, duration, conv.Quality{}, nil, 1, 0, false)
		srv.SetLastSelected(exec, commonAddr)
	}
	// execute or select
	token := srv.AddPending(id, commonAddr, objAddr, asduNum)
	if err := srv.SendCmd(sc, commonAddr); err != nil {
		srv.RemovePending(token)
		jslog.Log(jslog.LevelBasic, "MongoDB CMD CS - %s - Error sending command: %s", srv.Cfg.Name, err.Error())
		if useSbo {
			srv.ClearSelected() // the select never left: no execute may follow
		}
		setResult("cancelReason", "not connected")
		return
	}
	jslog.Log(jslog.LevelBasic, "MongoDB CMD CS - %s - TI %d OA %d Delivered", srv.Cfg.Name, asduNum, objAddr)
	setResult("delivered", true)
}
