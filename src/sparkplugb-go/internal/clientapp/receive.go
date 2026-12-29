/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Receiving: the session of a primary host application or an application. The
// library checks sequences and sessions and asks for the rebirths they need.
// The names and datatypes that data messages leave out are kept here.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	sparkplugb "github.com/otfabric/go-sparkplugb"
	"github.com/otfabric/go-sparkplugb/app"
	"github.com/otfabric/go-sparkplugb/host"
	"github.com/otfabric/go-sparkplugb/mqtt"
	"github.com/otfabric/go-sparkplugb/payload"
	pb "github.com/otfabric/go-sparkplugb/proto"
	"github.com/otfabric/go-sparkplugb/topic"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"sparkplugb-go/internal/drv"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// birthGrace is how long the tags of an edge node may wait for their birth
// before they are invalid.
var birthGrace = 10 * time.Second

// rebirthEvery is the least time between two rebirth requests of the driver to
// one edge node, so that a faulty one is not driven in a loop.
const rebirthEvery = 30 * time.Second

// station is what host.App and app.Application have in common.
type station interface {
	Connect(ctx context.Context) error
	Close(ctx context.Context) error
	RequestRebirth(ctx context.Context, groupID, nodeID string) error
	SendNodeCommand(ctx context.Context, groupID, nodeID string, metrics []*pb.Payload_Metric) error
	SendDeviceCommand(ctx context.Context, groupID, nodeID, deviceID string, metrics []*pb.Payload_Metric) error
}

// births is what the last birth of an edge node or a device said.
type births struct {
	names map[uint64]string      // by alias
	types map[string]pb.DataType // by address, members of templates included
	// metrics are the datatypes by name, for the commands.
	metrics map[string]pb.DataType
	// origins are the names as they were sent, by address, and shared the
	// addresses that more than one metric has (Motor/Speed and Motor|Speed).
	// Those are not received: a tag would mix the values of both.
	origins map[string]string
	shared  map[string]bool
}

func newBirths() *births {
	return &births{names: map[uint64]string{}, types: map[string]pb.DataType{}, metrics: map[string]pb.DataType{},
		origins: map[string]string{}, shared: map[string]bool{}}
}

type nodeState struct {
	own     *births
	devices map[string]*births
}

// shares tells whether a metric of a device has the address of a template
// member of the edge node, or the other way around with an empty device.
func (n *nodeState) shares(device, path, addr string) bool {
	other := n.own
	if device == "" {
		d, _, nested := strings.Cut(strings.TrimPrefix(addr, path+"/"), "/")
		if other = n.devices[d]; !nested || other == nil {
			return false
		}
	}
	_, ok := other.origins[addr]
	return ok
}

type grace struct{ since, due time.Time }

// receiver is one session of a host or an application.
type receiver struct {
	c  *Connection
	st station

	mu      sync.Mutex
	nodes   map[string]*nodeState // by group/node
	asked   map[string]time.Time  // rebirth requests, by group/node
	waiting map[string]grace      // paths whose births are awaited
	rebirth chan [2]string        // to be requested by the session goroutine
}

func newReceiver(c *Connection) *receiver {
	return &receiver{c: c, nodes: map[string]*nodeState{}, asked: map[string]time.Time{}, waiting: map[string]grace{},
		rebirth: make(chan [2]string, 1024)}
}

func (r *receiver) online() (nodes, devices int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, n := range r.nodes {
		nodes++
		devices += len(n.devices)
	}
	return nodes, devices
}

func nodeKey(group, node string) string { return group + "/" + node }

// newStation makes the library's side of the session.
func (r *receiver) newStation(e Endpoint, t mqtt.Transport, lost func()) (station, error) {
	cfg := r.c.Cfg
	t = &filteredTransport{Transport: t, filters: cfg.Topics, accept: r.c.accepts}
	if cfg.Role == RolePrimaryHost {
		return host.New(t, host.Config{HostID: cfg.ScadaHostID, BrokerURL: e.URL, ClientID: cfg.ClientID,
			Username: cfg.Username, Password: cfg.Password, Logger: libLogger{r.c},
			OnState: func(_, now host.State) {
				if now == host.Disconnected {
					lost()
				}
			},
			OnNodeBirth: r.nodeBirth, OnDeviceBirth: r.deviceBirth, OnNodeData: r.nodeData, OnDeviceData: r.deviceData,
			OnNodeDeath: r.nodeDeath, OnDeviceDeath: r.deviceDeath, OnNodeEvent: r.event})
	}
	return app.New(t, app.Config{BrokerURL: e.URL, ClientID: cfg.ClientID,
		Username: cfg.Username, Password: cfg.Password, Logger: libLogger{r.c},
		OnState: func(_, now app.State) {
			if now == app.Disconnected {
				lost()
			}
		},
		OnNodeBirth: r.nodeBirth, OnDeviceBirth: r.deviceBirth, OnNodeData: r.nodeData, OnDeviceData: r.deviceData,
		OnNodeDeath: r.nodeDeath, OnDeviceDeath: r.deviceDeath, OnNodeEvent: r.event})
}

// serveReceiver runs a session of a host or an application.
func (c *Connection) serveReceiver(ctx context.Context, e Endpoint, t mqtt.Transport) (up bool, err error) {
	r := newReceiver(c)
	ended := make(chan struct{})
	var once sync.Once
	st, err := r.newStation(e, t, func() { once.Do(func() { close(ended) }) })
	if err != nil {
		return false, err
	}
	r.st = st
	started := time.Now()
	c.mu.Lock()
	c.session = r
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.session = nil
		c.mu.Unlock()
		cctx, cancel := context.WithTimeout(context.Background(), closeTimeout)
		defer cancel()
		if err := st.Close(cctx); err != nil {
			c.log.Info("disconnection: " + err.Error())
		}
	}()
	cctx, cancel := context.WithTimeout(ctx, connectTimeout)
	err = st.Connect(cctx)
	cancel()
	if err != nil {
		return false, err
	}
	jslog.Log(jslog.LevelBasic, "%s: connected to %s as %s", c.Cfg.Name, e, c.Cfg.Role)
	c.stat(func(s *Stats) { s.Sessions++; s.Status = statusConnected })
	// The tags hold what an earlier session received: those that the edge nodes
	// do not confirm within the grace become invalid.
	r.await(namespace, started)
	for _, n := range c.taggedNodes() {
		r.askRebirth(n[0], n[1])
	}
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return true, ctx.Err()
		case <-ended:
			return true, errors.New("the MQTT session ended")
		case n := <-r.rebirth:
			rctx, cancel := context.WithTimeout(ctx, connectTimeout)
			err := st.RequestRebirth(rctx, n[0], n[1])
			cancel()
			if err != nil {
				c.log.Info("rebirth request to " + nodeKey(n[0], n[1]) + ": " + err.Error())
				continue
			}
			c.stat(func(s *Stats) { s.Rebirths++ })
		case now := <-tick.C:
			r.expireWaiting(now)
		}
	}
}

// askRebirth asks an edge node for its births, unless it was just asked.
func (r *receiver) askRebirth(group, node string) {
	k, now := nodeKey(group, node), time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	if t, ok := r.asked[k]; ok && now.Sub(t) < rebirthEvery {
		return
	}
	select {
	case r.rebirth <- [2]string{group, node}:
		r.asked[k] = now
	default: // asked again with the next message
	}
}

// await makes the tags under path invalid after the grace, those that got no
// value since.
func (r *receiver) await(path string, since time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.waiting[path] = grace{since: since, due: time.Now().Add(birthGrace)}
}

func (r *receiver) expireWaiting(now time.Time) {
	var paths []string
	var since []time.Time
	r.mu.Lock()
	for p, g := range r.waiting {
		if !now.Before(g.due) {
			paths, since = append(paths, p), append(since, g.since)
			delete(r.waiting, p)
		}
	}
	r.mu.Unlock()
	for i, p := range paths {
		r.c.expire(p, since[i])
	}
}

// --- messages ---------------------------------------------------------------
//
// The library calls these one at a time, in the order of the messages, on a
// goroutine that its transport does not wait for.

func (r *receiver) nodeBirth(group, node string, metrics []*pb.Payload_Metric) {
	at := time.Now()
	n := &nodeState{own: newBirths(), devices: map[string]*births{}}
	path := NodePath(group, node)
	r.mu.Lock()
	r.nodes[nodeKey(group, node)] = n // the devices are offline until their DBIRTH
	r.mu.Unlock()
	r.c.stat(func(s *Stats) { s.Births++ })
	r.await(path, at)
	r.receive(group, node, "", n.own, metrics, topic.NBIRTH, at)
}

func (r *receiver) deviceBirth(group, node, device string, metrics []*pb.Payload_Metric) {
	at := time.Now()
	r.mu.Lock()
	n := r.nodes[nodeKey(group, node)]
	b := newBirths()
	if n != nil {
		n.devices[device] = b
	}
	r.mu.Unlock()
	if n == nil {
		return // the library asks an unknown edge node for its births
	}
	r.c.stat(func(s *Stats) { s.Births++ })
	r.receive(group, node, device, b, metrics, topic.DBIRTH, at)
	r.c.expire(DevicePath(group, node, device), at) // what the device has no more
}

func (r *receiver) nodeData(group, node string, metrics []*pb.Payload_Metric) {
	r.mu.Lock()
	n := r.nodes[nodeKey(group, node)]
	r.mu.Unlock()
	if n != nil {
		r.c.stat(func(s *Stats) { s.Data++ })
		r.receive(group, node, "", n.own, metrics, topic.NDATA, time.Now())
	}
}

func (r *receiver) deviceData(group, node, device string, metrics []*pb.Payload_Metric) {
	r.mu.Lock()
	n := r.nodes[nodeKey(group, node)]
	var b *births
	if n != nil {
		b = n.devices[device]
	}
	r.mu.Unlock()
	if n == nil {
		return
	}
	if b == nil { // a device without a birth
		r.askRebirth(group, node)
		return
	}
	r.c.stat(func(s *Stats) { s.Data++ })
	r.receive(group, node, device, b, metrics, topic.DDATA, time.Now())
}

func (r *receiver) nodeDeath(group, node string) {
	path := NodePath(group, node)
	r.mu.Lock()
	delete(r.nodes, nodeKey(group, node))
	delete(r.waiting, path)
	r.mu.Unlock()
	r.c.stat(func(s *Stats) { s.Deaths++ })
	jslog.Log(jslog.LevelDetailed, "%s: edge node %s is offline", r.c.Cfg.Name, nodeKey(group, node))
	r.c.expire(path, time.Now())
}

func (r *receiver) deviceDeath(group, node, device string) {
	r.mu.Lock()
	if n := r.nodes[nodeKey(group, node)]; n != nil {
		delete(n.devices, device)
	}
	r.mu.Unlock()
	r.c.stat(func(s *Stats) { s.Deaths++ })
	jslog.Log(jslog.LevelDetailed, "%s: device %s/%s is offline", r.c.Cfg.Name, nodeKey(group, node), device)
	r.c.expire(DevicePath(group, node, device), time.Now())
}

// item is a metric with its address and datatype known.
type item struct {
	addr string
	m    *pb.Payload_Metric
	dt   pb.DataType
}

// maxDepth bounds the templates inside templates.
const maxDepth = 32

// resolve adds a metric to out, or the members of a template. With birth it
// learns the datatypes and names; from is the name of the template around the
// metric. It reports false for a metric that the last birth does not explain.
func (b *births) resolve(out *[]item, path, from, name string, m *pb.Payload_Metric, birth bool, depth int) bool {
	origin := from + "\x00" + name
	addr := path + "/" + name
	if depth == 0 {
		addr = path + "/" + TopicStr(name)
	}
	dt := payload.Unknown
	if m.Datatype != nil {
		dt = pb.DataType(m.GetDatatype())
	}
	if dt == payload.Unknown {
		if dt = b.types[addr]; dt == payload.Unknown {
			return false
		}
	} else if birth {
		b.types[addr] = dt
	}
	t := m.GetTemplateValue()
	if t == nil {
		if was, ok := b.origins[addr]; ok && was != origin {
			if !birth {
				return false
			}
			b.shared[addr] = true
		} else if birth {
			b.origins[addr] = origin
		}
		*out = append(*out, item{addr, m, dt})
		return true
	}
	if t.GetIsDefinition() || depth >= maxDepth {
		return true
	}
	ok := true
	base := path + "/" + TopicStr(name)
	for _, member := range t.GetMetrics() {
		if member.GetName() == "" {
			continue
		}
		ok = b.resolve(out, base, origin, member.GetName(), member, birth, depth+1) && ok
	}
	return ok
}

func (r *receiver) receive(group, node, device string, b *births, metrics []*pb.Payload_Metric, t topic.MessageType, at time.Time) {
	birth := t == topic.NBIRTH || t == topic.DBIRTH
	path := DevicePath(group, node, device)
	items := make([]item, 0, len(metrics))
	known := true
	r.mu.Lock()
	for _, m := range metrics {
		name := m.GetName()
		switch {
		case name == "bdSeq" && t == topic.NBIRTH:
			continue
		case name == "" && m.Alias != nil:
			if name = b.names[m.GetAlias()]; name == "" {
				known = false
				continue
			}
		case name == "":
			continue
		}
		if birth {
			if m.Alias != nil {
				b.names[m.GetAlias()] = name
			}
			b.metrics[name] = pb.DataType(m.GetDatatype())
		}
		known = b.resolve(&items, path, "", name, m, birth, 0) && known
	}
	n := r.nodes[nodeKey(group, node)]
	shared := map[string]bool{}
	items = slices.DeleteFunc(items, func(i item) bool {
		if !b.shared[i.addr] && (n == nil || !n.shares(device, path, i.addr)) {
			return false
		}
		shared[i.addr] = true
		return true
	})
	r.mu.Unlock()
	if !known && !birth {
		r.askRebirth(group, node)
	}
	if !r.c.wants(group, node, device) {
		return
	}
	cot := cotSpontaneous
	if birth {
		cot = cotInterrogate
		if len(shared) > 0 {
			err := fmt.Errorf("not received, more than one metric has the address: %s",
				strings.Join(slices.Sorted(maps.Keys(shared)), ", "))
			jslog.Log(jslog.LevelBasic, "%s: %v", r.c.Cfg.Name, err)
			r.c.countError(err)
		}
	}
	r.c.stat(func(s *Stats) { s.Metrics += int64(len(items)) })
	for _, i := range items {
		r.c.ingest(i, cot, t.String(), at, birth)
	}
}

// namesControlDevice reports whether a command address without NCMD, read as
// node control, is also that of a metric of a device called Node Control: one
// that was born, or one a tag is of.
func (r *receiver) namesControlDevice(address string, a CommandAddress) bool {
	path := NodePath(a.Group, a.Node)
	prefix := path + "/" + nodeControl + "/"
	if !strings.HasPrefix(address, prefix) {
		return false
	}
	r.mu.Lock()
	n := r.nodes[nodeKey(a.Group, a.Node)]
	born := n != nil && n.devices[nodeControl] != nil
	r.mu.Unlock()
	if born {
		return true
	}
	r.c.mu.Lock()
	defer r.c.mu.Unlock()
	return slices.ContainsFunc(r.c.byNode[path], func(b *binding) bool { return strings.HasPrefix(b.Addr, prefix) })
}

// find gives the datatype of a metric of an online edge node or device, by its
// name or by the name as it is in the addresses of the tags.
func (r *receiver) find(a CommandAddress) (name string, dt pb.DataType, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := r.nodes[nodeKey(a.Group, a.Node)]
	if n == nil {
		return "", 0, errors.New("the edge node is offline")
	}
	b := n.own
	if a.Device != "" {
		if b = n.devices[a.Device]; b == nil {
			return "", 0, errors.New("the device is offline")
		}
	}
	if name, err = b.metric(a.Metric); err != nil {
		return "", 0, err
	}
	path := DevicePath(a.Group, a.Node, a.Device)
	if n.shares(a.Device, path, path+"/"+TopicStr(name)) {
		return "", 0, errors.New("a metric of the edge node and one of a device have this address")
	}
	return name, b.metrics[name], nil
}

// metric gives the name in the birth of the metric a command asks for.
func (b *births) metric(asked string) (name string, err error) {
	// a name that is not as in an address can only be that of the birth
	if _, ok := b.metrics[asked]; ok && TopicStr(asked) != asked {
		return asked, nil
	}
	for k := range b.metrics {
		if TopicStr(k) != asked {
			continue
		}
		if name != "" {
			return "", errors.New("two metrics have this name: use the name of the birth, with its slashes")
		}
		name = k
	}
	if name == "" {
		return "", errNoMetric
	}
	return name, nil
}

// event takes the security facts of the library.
func (r *receiver) event(e sparkplugb.NodeEvent) {
	switch e.Kind {
	case sparkplugb.EventMalformed:
		r.c.secProtocol(KindProtoBadResponse, e, "malformed message")
	case sparkplugb.EventBdSeqMismatch:
		r.c.secProtocol(KindProtoTxnMismatch, e, "death certificate of another session")
	case sparkplugb.EventSeqGap:
		r.c.secProtocol(KindProtoTxnMismatch, e, "message out of sequence")
	case sparkplugb.EventRebirthRequested:
		r.c.stat(func(s *Stats) { s.Rebirths++ })
	}
}

// --- tags -------------------------------------------------------------------

// accepts reports whether the messages of an edge node are taken: not those of
// the edge nodes this system publishes, unless topics names them.
func (c *Connection) accepts(group, node string) bool {
	c.mu.Lock()
	own := c.ownNodes[nodeKey(group, node)]
	c.mu.Unlock()
	if len(c.Cfg.Topics) == 0 {
		return !own
	}
	for _, f := range c.Cfg.Topics {
		if f.matchesNode(group, node) && (!own || f.Group == group && f.Node == node) {
			return true
		}
	}
	return false
}

// wants reports whether the metrics of a device, or of the edge node itself,
// are asked for.
func (c *Connection) wants(group, node, device string) bool {
	if len(c.Cfg.Topics) == 0 {
		return true
	}
	for _, f := range c.Cfg.Topics {
		if f.matches(group, node, device) {
			return true
		}
	}
	return false
}

// ingest publishes a metric to its tags, or asks for a tag.
func (c *Connection) ingest(i item, cot, message string, at time.Time, birth bool) {
	v := decode(i.m, i.dt, at)
	c.mu.Lock()
	defer c.mu.Unlock()
	if list := c.bindings[i.addr]; len(list) > 0 {
		for _, b := range list {
			c.pub.put(b, v, cot, message, at)
		}
		return
	}
	c.wantTag(i, v, cot, message, at, birth)
}

// expire makes the tags under a path invalid, those without a value since.
func (c *Connection) expire(path string, since time.Time) {
	lost := Value{Invalid: true, noData: true}
	c.mu.Lock()
	defer c.mu.Unlock()
	check := func(list []*binding) {
		for _, b := range list {
			if (path == namespace || underPath(b.Addr, path)) && !c.pub.seenSince(b, since) {
				c.pub.put(b, lost, cotSpontaneous, "", since)
			}
		}
	}
	if path == namespace {
		for _, list := range c.byNode {
			check(list)
		}
	} else if g, n, ok := SplitNode(path + "/"); ok {
		check(c.byNode[NodePath(g, n)])
	}
	for addr, t := range c.pending {
		if (path == namespace || underPath(addr, path)) && t.at.Before(since) {
			t.v.Invalid = true
		}
	}
}

// taggedNodes are the edge nodes of the tags.
func (c *Connection) taggedNodes() [][2]string {
	c.mu.Lock()
	paths := make([]string, 0, len(c.byNode))
	for p := range c.byNode {
		paths = append(paths, p)
	}
	c.mu.Unlock()
	var out [][2]string
	for _, p := range paths {
		if g, n, ok := SplitNode(p + "/"); ok && c.accepts(g, n) {
			out = append(out, [2]string{g, n})
		}
	}
	return out
}

func newBinding(doc bson.M) *binding {
	b := &binding{ID: doc["_id"], Tag: fieldStr(doc, "tag"), Addr: fieldStr(doc, "protocolSourceObjectAddress"),
		Type: fieldStr(doc, "type"), key: drv.AnyString(doc["_id"])}
	if sdu := jsmongo.GetDoc(doc, "sourceDataUpdate"); sdu != nil {
		b.saved = Value{Num: jsmongo.GetDouble(sdu, "valueAtSource", 0), Str: jsmongo.GetString(sdu, "valueStringAtSource", ""),
			JSON: jsmongo.GetString(sdu, "valueJsonAtSource", "")}
	}
	return b
}

// bind adds a tag (mu held).
func (c *Connection) bind(b *binding) {
	c.bindings[b.Addr] = append(c.bindings[b.Addr], b)
	if g, n, ok := SplitNode(b.Addr); ok {
		p := NodePath(g, n)
		c.byNode[p] = append(c.byNode[p], b)
	}
}

// SetBindings replaces the tags from realtimeData documents. The edge nodes of
// the new ones are asked for their births, to get their values.
func (c *Connection) SetBindings(docs []bson.M) {
	keep := map[string]bool{}
	fresh := map[[2]string]bool{}
	c.mu.Lock()
	known := map[string]*binding{}
	for _, list := range c.bindings {
		for _, b := range list {
			known[b.key+"|"+b.Addr] = b
		}
	}
	c.bindings, c.byNode = map[string][]*binding{}, map[string][]*binding{}
	for _, doc := range docs {
		b := newBinding(doc)
		if _, _, ok := SplitNode(b.Addr); !ok {
			c.log.Info("skipping tag " + b.Tag + " - its address is not " + namespace + "/group/node[/device]/metric: " + b.Addr)
			continue
		}
		if keep[b.key] {
			continue
		}
		keep[b.key] = true
		c.bind(b)
		if old := known[b.key+"|"+b.Addr]; old != nil {
			b.saved = old.saved // only read on start
		} else {
			g, n, _ := SplitNode(b.Addr)
			fresh[[2]string{g, n}] = true
		}
	}
	r := c.session
	c.mu.Unlock()
	c.pub.forget(keep)
	if len(fresh) > 0 {
		jslog.Log(jslog.LevelBasic, "%s: %d tags", c.Cfg.Name, len(keep))
	}
	if r == nil {
		return
	}
	for n := range fresh {
		if c.accepts(n[0], n[1]) {
			r.askRebirth(n[0], n[1])
		}
	}
}

// Reload reads again the tags and the edge nodes of this system.
func (c *Connection) Reload(ctx context.Context) error { return c.reload(ctx, false) }

func (c *Connection) reload(ctx context.Context, values bool) error {
	c.loadMu.Lock()
	defer c.loadMu.Unlock()
	if c.LoadOwnNodes != nil {
		own, err := c.LoadOwnNodes(ctx)
		if err != nil {
			return err
		}
		c.mu.Lock()
		c.ownNodes = own
		c.mu.Unlock()
	}
	if c.LoadBindings == nil {
		return nil
	}
	docs, err := c.LoadBindings(ctx, values)
	if err != nil {
		return err
	}
	c.SetBindings(docs)
	return nil
}

// --- transport --------------------------------------------------------------

// filteredTransport subscribes to what topics asks for instead of everything,
// and drops the messages of the edge nodes that are not accepted.
type filteredTransport struct {
	mqtt.Transport
	filters []Filter
	accept  func(group, node string) bool
}

// Subscribe implements mqtt.Transport.
func (t *filteredTransport) Subscribe(ctx context.Context, filter string, qos byte, h mqtt.MessageHandler) error {
	if filter != namespace+"/#" {
		return t.Transport.Subscribe(ctx, filter, qos, h)
	}
	pass := func(name string, data []byte) {
		if tp, err := topic.Parse(name); err == nil && tp.Type != topic.STATE && !t.accept(tp.GroupID, tp.EdgeNodeID) {
			return
		}
		h(name, data)
	}
	for _, f := range Subscriptions(t.filters) {
		if err := t.Transport.Subscribe(ctx, f, qos, pass); err != nil {
			return err
		}
	}
	return nil
}
