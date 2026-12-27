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

// The connection model and the value queue. Ports of DNP3Connection,
// Dnp3Value and enqueueValue() of the C++ client.

package clientapp

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"dnp3-go/internal/dnp3sec"
	"dnp3-go/internal/dnp3util"

	"github.com/dscsystems/go-dnp3/channel"
	"github.com/dscsystems/go-dnp3/master"
	"github.com/dscsystems/go-dnp3/secevent"
	"github.com/riclolsen/json-scada/src/go-common/jsfiles"
	"github.com/riclolsen/json-scada/src/go-common/jstags"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// Driver identity.
const (
	ProtocolDriverName = "DNP3"
	DriverVersion      = "0.11.2"
	DriverMessage      = "{json:scada} DNP3 Client Driver (Go)"
)

// DataBufferLimit is how many values may wait for the MongoDB writer before
// the queue starts folding an event into the entry already held for its point.
// Nothing is dropped: see ValueQueue.
//
// The C++ driver's figure was 10000, and there it was the point at which values
// were thrown away. Here it only decides when event sequences stop being kept
// whole, so a larger figure buys sequence-of-events fidelity through a longer
// burst and costs memory only while the writer is behind — roughly 150 bytes
// per waiting value, so about 8 MB at this limit.
const DataBufferLimit = 50000

// AutoKeyMultiplier spaces the _id ranges of auto-created tags per connection.
const AutoKeyMultiplier = 1000000.0

// RangeScan is one entry of the rangeScans array.
type RangeScan struct {
	Group        int
	Variation    int
	StartAddress int
	StopAddress  int
	Period       int
}

// Connection is one protocolConnections document plus the runtime state of its
// DNP3 session.
type Connection struct {
	ProtocolDriverInstanceNumber int
	ProtocolConnectionNumber     int
	Name                         string
	Enabled                      bool
	CommandsEnabled              bool
	ConnectionMode               string
	IPAddressLocalBind           string
	IPAddresses                  []string
	PortName                     string
	BaudRate                     int
	Parity                       string
	StopBits                     string
	Handshake                    string
	AsyncOpenDelay               int
	AllowTLSv10                  bool
	AllowTLSv11                  bool
	AllowTLSv12                  bool
	AllowTLSv13                  bool
	CipherList                   string
	LocalCertFilePath            string
	PeerCertFilePath             string
	PrivateKeyFilePath           string
	LocalLinkAddress             int
	RemoteLinkAddress            int
	GIInterval                   int
	Class0ScanInterval           int
	Class1ScanInterval           int
	Class2ScanInterval           int
	Class3ScanInterval           int
	RangeScans                   []RangeScan
	TimeSyncMode                 int
	EnableUnsolicited            bool
	AutoCreateTags               bool
	// PeerIdentification reads the outstation's device attributes on every
	// connection into stats.peerIdentity and reports their changes.
	PeerIdentification bool
	// storedIdentity is stats.peerIdentity as the connection document held
	// it at startup, the reference for changes across a restart.
	storedIdentity bson.M

	// Files is the file transfer of the connection; Username and Password
	// sign in for it, on devices that ask.
	Files              jsfiles.Settings
	Username, Password string

	// Runtime state.

	// Sec is the connection's security state (identity, command events),
	// and policy the go-dnp3 security policy of its session and bus.
	Sec    *dnp3sec.Client
	policy *secevent.Policy

	// Chan is the sub-channel of the shared bus this session runs on.
	Chan channel.Channel
	// Group is the bus the connection is on, shared with its multi-drop peers.
	Group *dnp3util.Group

	mu      sync.Mutex
	session *master.Session
	cancel  context.CancelFunc

	connected atomic.Bool
	// integrityAsked is true while an integrity scan is about to be asked for
	// (scangate.go).
	integrityAsked atomic.Bool
	// wasConnected tracks the previous poll of Connected(), so a fall to
	// disconnected can invalidate the connection's points exactly once.
	wasConnected bool
	// identifiedConn is the session connection count (master.Stats
	// .Connections) last identified: a reconnection between two polls of
	// Connected() is still a new connection to identify. identifiedSession is
	// the session that count belongs to: each session counts from 1.
	identifiedConn    uint64
	identifiedSession *master.Session

	// commands runs the connection's commands in order, one at a time.
	commands commandRunner

	// Touched only by the MongoDB writer goroutine, after the initial preload.
	// tagKeys allocates _id values inside this connection's partition.
	tagKeys           jstags.KeyAllocator
	insertedAddresses map[[2]int]bool
}

// Session returns the running session, or nil while this node is standby.
func (c *Connection) Session() *master.Session {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.session
}

// setSession stores the session and its cancel function.
func (c *Connection) setSession(s *master.Session, cancel context.CancelFunc) {
	c.mu.Lock()
	c.session, c.cancel = s, cancel
	c.mu.Unlock()
}

// stopSession cancels the session's context and forgets it.
func (c *Connection) stopSession() {
	c.mu.Lock()
	cancel := c.cancel
	c.session, c.cancel = nil, nil
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	c.connected.Store(false)
}

// Connected reports whether the DNP3 session has a live link.
func (c *Connection) Connected() bool { return c.connected.Load() }

// ChannelSpec describes this connection's physical channel.
func (c *Connection) ChannelSpec() dnp3util.ChannelSpec {
	return dnp3util.ChannelSpec{
		Name:               c.Name,
		Mode:               c.ConnectionMode,
		IPAddresses:        c.IPAddresses,
		IPAddressLocalBind: c.IPAddressLocalBind,
		PortName:           c.PortName,
		BaudRate:           c.BaudRate,
		Parity:             c.Parity,
		StopBits:           c.StopBits,
		Handshake:          c.Handshake,
		AsyncOpenDelayMs:   c.AsyncOpenDelay,
		LocalCertFilePath:  c.LocalCertFilePath,
		PeerCertFilePath:   c.PeerCertFilePath,
		PrivateKeyFilePath: c.PrivateKeyFilePath,
		CipherList:         c.CipherList,
		AllowTLSv10:        c.AllowTLSv10,
		AllowTLSv11:        c.AllowTLSv11,
		AllowTLSv12:        c.AllowTLSv12,
		AllowTLSv13:        c.AllowTLSv13,
	}
}

// shortestScanPeriod is the fastest configured poll, used only for the
// multi-drop pacing warning.
func (c *Connection) shortestScanPeriod() int {
	best := 0
	consider := func(p int) {
		if p > 0 && (best == 0 || p < best) {
			best = p
		}
	}
	consider(c.GIInterval)
	consider(c.Class0ScanInterval)
	consider(c.Class1ScanInterval)
	consider(c.Class2ScanInterval)
	consider(c.Class3ScanInterval)
	for _, rs := range c.RangeScans {
		consider(rs.Period)
	}
	return best
}

// Dnp3Value is one measurement on its way to realtimeData.
type Dnp3Value struct {
	Address     int
	BaseGroup   int
	Group       int
	Variation   int
	Value       float64
	ValueString string
	// COT is always 20 in the C++ driver, and stays so (quirk Q4).
	COT                int
	ServerTimestamp    int64
	HasSourceTimestamp bool
	SourceTimestamp    int64
	TimeTagOk          bool
	Quality            dnp3util.Quality
	ConnNumber         int
	// IsEvent distinguishes an event from a static read.
	IsEvent bool
	// Invalidate is not a measurement: the connection lost its link, so its
	// points are to be marked invalid at this place in the queue.
	Invalidate bool
	// Seq identifies the value in realtimeData (driverSequence).
	Seq int64
	// Retry marks a value a failed write may already have applied.
	Retry bool
}

// ValueQueue carries acquired values from the DNP3 sessions to the MongoDB
// writer.
//
// It never loses a point. The C++ driver's queue drops its oldest entry once
// its limit is reached, which on a large outstation means the points that
// arrive first in every integrity poll are the ones discarded every time — and
// with autoCreateTags on, a discarded value is a tag that is never created at
// all. Bounding the queue by coalescing instead of by dropping keeps that from
// happening, at the cost described below.
//
// Statics and events are treated differently because they mean different
// things. A static read is a snapshot, so a newer one replaces an older one for
// the same point and nothing is lost. An event is a discrete occurrence — a
// point that went on, off and on again produced three of them, and that
// sequence is what a class 1 poll exists to collect — so events are kept
// whole.
//
// Under pressure past DataBufferLimit the events of one point coalesce too.
// Losing the intermediate values of a chattering point is a fair degradation;
// losing the point altogether is not.
type ValueQueue struct {
	mu     sync.Mutex
	cond   *sync.Cond
	values []Dnp3Value
	// coalesceAt holds, per point, the index of the entry a newer value may
	// replace. A point is absent from it while its most recent entry is an
	// event, so a later static appends after that event rather than jumping
	// in front of it.
	coalesceAt map[valueKey]int
	// squashed counts values folded into an existing entry because the queue
	// was over the threshold, for the writer to report.
	squashed int
	// seq numbers the values pushed, from the start time of the process.
	seq    int64
	closed bool
}

// valueKey identifies the point a value belongs to.
type valueKey struct {
	conn      int
	baseGroup int
	address   int
}

func keyOf(v Dnp3Value) valueKey {
	return valueKey{conn: v.ConnNumber, baseGroup: v.BaseGroup, address: v.Address}
}

// NewValueQueue returns an empty queue.
func NewValueQueue() *ValueQueue {
	q := &ValueQueue{coalesceAt: map[valueKey]int{}, seq: time.Now().UnixMicro()}
	q.cond = sync.NewCond(&q.mu)
	return q
}

// Push enqueues a value.
func (q *ValueQueue) Push(v Dnp3Value) {
	q.mu.Lock()
	if v.Invalidate {
		q.values = append(q.values, v)
		q.barrier(v.ConnNumber)
		q.mu.Unlock()
		q.cond.Signal()
		return
	}
	q.seq++
	v.Seq = q.seq
	key := keyOf(v)

	// Past the threshold everything coalesces, events included: the queue then
	// holds one entry per point and cannot grow with the arrival rate.
	underPressure := len(q.values) >= DataBufferLimit

	if !v.IsEvent || underPressure {
		if idx, ok := q.coalesceAt[key]; ok {
			if v.IsEvent {
				q.squashed++
			}
			q.values[idx] = v
			q.mu.Unlock()
			q.cond.Signal()
			return
		}
		q.values = append(q.values, v)
		q.coalesceAt[key] = len(q.values) - 1
		q.mu.Unlock()
		q.cond.Signal()
		return
	}

	// An event in normal conditions: keep it, and stop any later static for
	// this point from being folded into an entry that now sits behind it.
	q.values = append(q.values, v)
	delete(q.coalesceAt, key)
	q.mu.Unlock()
	q.cond.Signal()
}

// barrier keeps a later value of a connection from being folded into an entry
// queued before its invalidation. q.mu is held.
func (q *ValueQueue) barrier(conn int) {
	for k := range q.coalesceAt {
		if k.conn == conn {
			delete(q.coalesceAt, k)
		}
	}
}

// Drain takes everything queued, blocking until there is something or the
// queue is closed. It returns nil once closed and empty, and the number of
// values that had to be folded together because the queue was over its
// threshold.
func (q *ValueQueue) Drain() ([]Dnp3Value, int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.values) == 0 && !q.closed {
		q.cond.Wait()
	}
	batch, squashed := q.values, q.squashed
	q.values, q.squashed = nil, 0
	clear(q.coalesceAt)
	return batch, squashed
}

// Requeue puts back, ahead of anything queued since, a batch the writer took
// with Drain and could not write. Order is kept, so an event sequence is
// written as it arrived; the coalescing index is rebuilt to point at the
// newest static of each point, wherever it now sits.
func (q *ValueQueue) Requeue(batch []Dnp3Value) {
	if len(batch) == 0 {
		return
	}
	q.mu.Lock()
	values := make([]Dnp3Value, 0, len(batch)+len(q.values))
	values = append(values, batch...)
	values = append(values, q.values...)
	q.values = values
	clear(q.coalesceAt)
	for i, v := range q.values {
		if v.Invalidate {
			q.barrier(v.ConnNumber)
		} else if v.IsEvent {
			delete(q.coalesceAt, keyOf(v))
		} else {
			q.coalesceAt[keyOf(v)] = i
		}
	}
	q.mu.Unlock()
	q.cond.Signal()
}

// Discard drops everything queued, reporting how many values it dropped.
func (q *ValueQueue) Discard() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := len(q.values)
	q.values, q.squashed = nil, 0
	clear(q.coalesceAt)
	return n
}

// Len reports how many values are waiting.
func (q *ValueQueue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.values)
}

// Close wakes a blocked Drain so the writer can exit.
func (q *ValueQueue) Close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.cond.Broadcast()
}
