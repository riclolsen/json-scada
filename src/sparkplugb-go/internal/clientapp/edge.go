/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// The session of an edge node: births, data and the commands of the hosts.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"sparkplugb-go/internal/drv"

	"github.com/otfabric/go-sparkplugb/edge"
	"github.com/otfabric/go-sparkplugb/mqtt"
	"github.com/otfabric/go-sparkplugb/payload"
	pb "github.com/otfabric/go-sparkplugb/proto"
	"github.com/otfabric/go-sparkplugb/topic"

	sparkplugb "github.com/otfabric/go-sparkplugb"
	"github.com/riclolsen/json-scada/src/go-common/jscommands"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"google.golang.org/protobuf/proto"
)

// BdSeqStore keeps the bdSeq of an edge node between runs.
type BdSeqStore = edge.BdSeqStore

// MongoBdSeq keeps the bdSeq in the document of the driver instance, which the
// nodes of a redundant pair share.
type MongoBdSeq struct {
	Coll       *mongo.Collection
	Instance   int
	ConnNumber float64
}

func (m MongoBdSeq) filter() bson.M {
	return bson.M{"protocolDriver": App.Name, "protocolDriverInstanceNumber": m.Instance}
}

func (m MongoBdSeq) key() string {
	return "conn" + strings.ReplaceAll(drv.JSNumberString(m.ConnNumber), ".", "_")
}

// LoadBdSeq implements edge.BdSeqStoreContext.
func (m MongoBdSeq) LoadBdSeq(ctx context.Context) (uint64, error) {
	var doc bson.M
	err := m.Coll.FindOne(ctx, m.filter(), options.FindOne().SetProjection(bson.M{"sparkplugBdSeq": 1})).Decode(&doc)
	if err != nil {
		return 0, err
	}
	// without one the first session is 0
	return uint64(jsmongo.GetDouble(jsmongo.GetDoc(doc, "sparkplugBdSeq"), m.key(), 255)) & 0xFF, nil
}

// StoreBdSeq implements edge.BdSeqStoreContext.
func (m MongoBdSeq) StoreBdSeq(ctx context.Context, bdSeq uint64) error {
	_, err := m.Coll.UpdateOne(ctx, m.filter(), bson.M{"$set": bson.M{"sparkplugBdSeq." + m.key(): float64(bdSeq)}})
	return err
}

// Load implements edge.BdSeqStore.
func (m MongoBdSeq) Load() (uint64, error) { return m.LoadBdSeq(context.Background()) }

// Store implements edge.BdSeqStore.
func (m MongoBdSeq) Store(bdSeq uint64) error { return m.StoreBdSeq(context.Background(), bdSeq) }

const (
	// dataMax is the most metrics of one data message.
	dataMax = 500
	// commandsMax is how many commands may wait.
	commandsMax = 1000
	// birthSizeWarn is the size of a birth that brokers may refuse.
	birthSizeWarn = 256 << 10

	metricRebirth    = "Node Control/Rebirth"
	metricReboot     = "Node Control/Reboot"
	metricNextServer = "Node Control/Next Server"
)

var (
	// birthEvery is the least time between births for new or removed tags, so
	// that an import of tags is not a birth for each one.
	birthEvery = 30 * time.Second
	// askedBirthEvery is the least time between the births the hosts ask for.
	askedBirthEvery = time.Second
	// hostWait is how long an edge node with other brokers waits for its
	// primary host on one of them.
	hostWait = 30 * time.Second
)

// errTaken is the answer to every command: the driver does itself what the
// library would do.
var errTaken = errors.New("taken by the driver")

// edgeSession is one session of an edge node.
type edgeSession struct {
	c    *Connection
	node *edge.Node

	asked chan struct{} // a rebirth is asked for
	end   chan error    // the session is to end
}

// serveEdge runs a session of an edge node.
func (c *Connection) serveEdge(ctx context.Context, e Endpoint, t mqtt.Transport) (up bool, err error) {
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case <-c.feed.isReady():
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s := &edgeSession{c: c, asked: make(chan struct{}, 1), end: make(chan error, 1)}
	states := make(chan edge.State, 64)
	hostOff := make(chan struct{}, 1)
	commands := make(chan edgeCommand, commandsMax)
	s.node, err = edge.New(t, edge.Config{GroupID: c.Cfg.GroupID, EdgeNodeID: c.Cfg.EdgeNodeID, BrokerURL: e.URL,
		ClientID: c.Cfg.ClientID, Username: c.Cfg.Username, Password: c.Cfg.Password, PrimaryHostID: c.Cfg.PrimaryHostID,
		Logger: libLogger{c}, RetryPolicy: sparkplugb.NoRetry(), BdSeqStore: c.BdSeq,
		OnState: func(_, now edge.State) {
			select {
			case states <- now:
			case <-ctx.Done():
			}
		},
		OnHostState: func(r edge.HostStateReport) {
			if r.Outcome == edge.HostOffline {
				select {
				case hostOff <- struct{}{}:
				default:
				}
			}
		},
		AuthorizeCommand: func(_ context.Context, cmd edge.Command) error {
			select {
			case commands <- c.arrived(cmd, time.Now()):
			default:
				jslog.Log(jslog.LevelBasic, "%s: command refused, too many are waiting", c.Cfg.Name)
			}
			return errTaken
		}})
	if err != nil {
		return false, err
	}
	defer func() {
		c.feed.offline()
		cctx, stop := context.WithTimeout(context.Background(), closeTimeout)
		defer stop()
		if err := s.node.Close(cctx); err != nil {
			c.log.Info("disconnection: " + err.Error())
		}
	}()
	cctx, stop := context.WithTimeout(ctx, connectTimeout)
	err = s.node.Connect(cctx)
	stop()
	if err != nil {
		return false, err
	}
	jslog.Log(jslog.LevelBasic, "%s: connected to %s as %s", c.Cfg.Name, e, c.Cfg.Role)
	handled := make(chan struct{})
	go func() {
		defer close(handled)
		s.commands(ctx, commands)
	}()
	defer func() {
		cancel()
		<-handled
	}()

	giveUp := time.NewTimer(hostWait)
	defer giveUp.Stop()
	birth := time.NewTimer(time.Hour)
	defer birth.Stop()
	var born, due time.Time // of the last birth and of the next
	plan := func(every time.Duration) {
		if at := born.Add(every); !born.IsZero() && (due.IsZero() || at.Before(due)) {
			due = at
			birth.Reset(time.Until(at))
		}
	}
	for {
		select {
		case <-ctx.Done():
			return up, ctx.Err()
		case err := <-s.end:
			return up, err
		case st := <-states:
			switch st {
			case edge.WaitingForPrimaryHost:
				jslog.Log(jslog.LevelBasic, "%s: waiting for the primary host %s", c.Cfg.Name, c.Cfg.PrimaryHostID)
				c.stat(func(s *Stats) { s.Status = statusWaiting })
			case edge.Online:
				c.stat(func(s *Stats) { s.Sessions++; s.Status = statusConnected })
				up = true
				if err := s.birth(ctx); err != nil {
					return up, err
				}
				born = time.Now()
			case edge.Disconnected, edge.Closed:
				select {
				case <-hostOff:
					return up, errHostOffline
				case <-time.After(500 * time.Millisecond): // reported apart from the state
				case <-ctx.Done():
				}
				return up, errors.New("the MQTT session ended")
			}
		case <-giveUp.C:
			if !up && len(c.Cfg.Endpoints) > 1 {
				return false, fmt.Errorf("the primary host %s is not online there", c.Cfg.PrimaryHostID)
			}
		case <-s.asked:
			plan(askedBirthEvery)
		case <-c.feed.wake:
			if born.IsZero() {
				continue // the birth has it
			}
			if c.feed.needsBirth() {
				plan(birthEvery)
			}
			if !sleepCtx(ctx, batchWait) {
				continue
			}
			if err := s.data(ctx); err != nil {
				return up, err
			}
		case <-birth.C:
			if due.IsZero() {
				continue
			}
			due = time.Time{}
			if err := s.birth(ctx); err != nil {
				return up, err
			}
			born = time.Now()
		}
	}
}

// nodeMetrics are the metrics of the edge node itself.
func (s *edgeSession) nodeMetrics() []*pb.Payload_Metric {
	var out []*pb.Payload_Metric
	add := func(name string, dt pb.DataType, v any) {
		if m, err := payload.NewMetric(name, dt, v); err == nil {
			out = append(out, m)
		}
	}
	add("Properties/sw_version", payload.String, App.Name+" "+App.Version)
	add("Properties/hw_version", payload.String, "{json:scada}")
	if s.c.Cfg.CommandsEnabled {
		add(metricReboot, payload.Boolean, false)
		if len(s.c.Cfg.Endpoints) > 1 {
			add(metricNextServer, payload.Boolean, false)
		}
	}
	return out
}

// birth publishes the births, with all the tags.
func (s *edgeSession) birth(ctx context.Context) error {
	c := s.c
	points := c.feed.birth()
	// what waited is of the births that end here, and goes before the new ones
	if err := s.send(ctx, c.feed.ended()); err != nil {
		return err
	}
	metrics := make([]*pb.Payload_Metric, 0, len(points))
	sent := make([]point, 0, len(points))
	size := 0
	for _, p := range points {
		m, err := p.metric(true)
		if err != nil {
			jslog.Log(jslog.LevelBasic, "%s: tag %s not published: %v", c.Cfg.Name, p.name, err)
			continue
		}
		size += proto.Size(m) + 3
		metrics, sent = append(metrics, m), append(sent, p)
	}
	if size > birthSizeWarn {
		jslog.Log(jslog.LevelBasic, "%s: the birth has %d tags and %d KiB, the broker must allow messages of this size",
			c.Cfg.Name, len(metrics), size>>10)
	}
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	own := s.nodeMetrics()
	if c.Cfg.DeviceID == "" {
		own = append(own, metrics...)
	}
	if err := s.node.PublishBirth(ctx, own); err != nil {
		return fmt.Errorf("NBIRTH: %w", err)
	}
	births := int64(1)
	if c.Cfg.DeviceID != "" {
		if err := s.node.PublishDeviceBirth(ctx, c.Cfg.DeviceID, metrics); err != nil {
			return fmt.Errorf("DBIRTH: %w", err)
		}
		births++
	}
	c.feed.published(sent)
	jslog.Log(jslog.LevelDetailed, "%s: birth published with %d tags", c.Cfg.Name, len(metrics))
	c.stat(func(s *Stats) { s.Births += births; s.Metrics += int64(len(metrics)) })
	return nil
}

// data publishes the changes that wait now. Those that come meanwhile are for
// the next call, so that a steady flow of them does not keep the session from
// its births and commands.
func (s *edgeSession) data(ctx context.Context) error {
	return s.send(ctx, s.c.feed.waiting())
}

// send publishes changes in messages of up to dataMax metrics.
func (s *edgeSession) send(ctx context.Context, waiting []point) error {
	c := s.c
	for len(waiting) > 0 {
		points := waiting[:min(len(waiting), dataMax)]
		waiting = waiting[len(points):]
		metrics := make([]*pb.Payload_Metric, 0, len(points))
		for _, p := range points {
			m, err := p.metric(false)
			if err != nil {
				jslog.Log(jslog.LevelBasic, "%s: value of %s not published: %v", c.Cfg.Name, p.name, err)
				continue
			}
			metrics = append(metrics, m)
		}
		if len(metrics) == 0 {
			continue
		}
		pctx, cancel := context.WithTimeout(ctx, connectTimeout)
		var err error
		if c.Cfg.DeviceID == "" {
			err = s.node.PublishNodeData(pctx, metrics)
		} else {
			err = s.node.PublishDeviceData(pctx, c.Cfg.DeviceID, metrics)
		}
		cancel()
		if err != nil {
			return fmt.Errorf("data: %w", err)
		}
		c.stat(func(s *Stats) { s.Data++; s.Metrics += int64(len(metrics)) })
	}
	return nil
}

// --- commands ---------------------------------------------------------------

// edgeCommand is a command as it arrived. What it is for is settled then: when
// its turn comes, a later birth may have given the name or alias to another tag.
type edgeCommand struct {
	edge.Command
	at      time.Time
	targets []*point // of the metrics, nil for one that is not in the birth
}

func (c *Connection) arrived(cmd edge.Command, at time.Time) edgeCommand {
	out := edgeCommand{Command: cmd, at: at, targets: make([]*point, len(cmd.Metrics))}
	for i, m := range cmd.Metrics {
		if p, ok := c.feed.find(m.Name, m.Alias); ok {
			out.targets[i] = &p
		}
	}
	return out
}

// deadline is the last moment the command may be acted on.
func (cmd edgeCommand) deadline() time.Time { return drv.CommandDeadline(cmd.at, cmd.at) }

var errLate = refusal{KindCmdStaleTime, "the command waited too long"}

func (s *edgeSession) commands(ctx context.Context, in <-chan edgeCommand) {
	for {
		select {
		case <-ctx.Done():
			return
		case cmd := <-in:
			s.command(ctx, cmd)
		}
	}
}

func isTrue(m *pb.Payload_Metric) bool { return m.GetBooleanValue() && !m.GetIsNull() }

// command acts on an NCMD or DCMD.
func (s *edgeSession) command(ctx context.Context, cmd edgeCommand) {
	c := s.c
	device := ""
	if cmd.Type == topic.DCMD {
		device = cmd.DeviceID
	}
	for i, m := range cmd.Metrics {
		name := m.Name
		control := cmd.Type == topic.NCMD && strings.HasPrefix(name, "Node Control/")
		var err error
		switch {
		case control && name == metricRebirth:
			if isTrue(m.Metric) {
				jslog.Log(jslog.LevelDetailed, "%s: rebirth asked for", c.Cfg.Name)
				c.stat(func(s *Stats) { s.Rebirths++ })
				select {
				case s.asked <- struct{}{}:
				default:
				}
			}
			continue
		case control && !c.Cfg.CommandsEnabled:
			err = refusal{KindCmdRejected, "commands are disabled on the connection"}
		case !time.Now().Before(cmd.deadline()):
			err = errLate
		case control && name == metricReboot:
			if isTrue(m.Metric) {
				s.finish(errReboot)
			}
			continue
		case control && name == metricNextServer && len(c.Cfg.Endpoints) > 1:
			if isTrue(m.Metric) {
				s.finish(errNextServer)
			}
			continue
		case device != c.Cfg.DeviceID || control:
			err = refusal{KindCmdObjectUnknown, "no such metric"}
		default:
			err = s.queue(ctx, m, cmd.targets[i], cmd)
		}
		if err == nil {
			c.stat(func(s *Stats) { s.Commands++ })
			continue
		}
		if name == "" && m.HasAlias {
			name = fmt.Sprintf("alias %d", m.Alias)
		}
		jslog.Log(jslog.LevelBasic, "%s: command to %s refused: %v", c.Cfg.Name, name, err)
		if r := (refusal{}); errors.As(err, &r) && r.kind != "" {
			c.secCommandRefused(bson.M{"tag": name,
				"protocolSourceObjectAddress": DevicePath(c.Cfg.GroupID, c.Cfg.EdgeNodeID, device) + "/" + name}, r.kind, r.desc)
		} else {
			c.countError(err)
		}
	}
}

func (s *edgeSession) finish(why error) {
	select {
	case s.end <- why:
	default:
	}
}

// queue puts a command received for p in commandsQueue, for the connection the
// tag belongs to. It is stamped with its arrival, from which the driver that
// executes it counts its age.
func (s *edgeSession) queue(ctx context.Context, m edge.CommandMetric, p *point, cmd edgeCommand) error {
	c := s.c
	if !c.Cfg.CommandsEnabled {
		return refusal{KindCmdRejected, "commands are disabled on the connection"}
	}
	switch {
	case p == nil:
		return refusal{KindCmdObjectUnknown, "no such tag"}
	case !p.command:
		return refusal{KindCmdRejected, "the tag is not a command"}
	case m.Metric.GetIsNull() || m.Metric.GetValue() == nil:
		return refusal{KindCmdRejected, "the command has no value"}
	}
	if c.Active != nil && !c.Active() {
		return refusal{desc: "this node is not the active one"}
	}
	dctx, stop := context.WithDeadline(ctx, cmd.deadline())
	defer stop()
	rctx, cancel := context.WithTimeout(dctx, jscommands.WriteTimeout)
	defer cancel()
	tag, err := c.Points.Point(rctx, p.id) // as it is now
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return fmt.Errorf("the command tag could not be read: %w", err)
	}
	if now, ok := newPoint(c.Cfg, tag); !ok || !now.sameMetric(*p) {
		return refusal{KindCmdObjectUnknown, "the tag changed since the last birth"}
	}
	if !jsmongo.GetBool(tag, "enabled", true) {
		return refusal{KindCmdRejected, "the command tag is disabled"}
	}
	if fieldStr(tag, "protocolSourceObjectAddress") == "" {
		return refusal{KindCmdRejected, "the command tag has no protocolSourceObjectAddress"}
	}
	if why := c.Points.Blocked(rctx, tag); why != "" {
		return refusal{KindCmdRejected, why}
	}
	num, str, err := received(m.Metric, p.dt, jsmongo.GetDouble(tag, "kconv1", 1), jsmongo.GetDouble(tag, "kconv2", 0))
	if err != nil {
		return refusal{KindCmdRejected, err.Error()}
	}
	source := func(key string) any {
		if v := tag[key]; v != nil {
			return v
		}
		return 0.0
	}
	doc := bson.M{
		"protocolSourceConnectionNumber": jsmongo.GetDouble(tag, "protocolSourceConnectionNumber", 0),
		"protocolSourceCommonAddress":    source("protocolSourceCommonAddress"),
		"protocolSourceObjectAddress":    source("protocolSourceObjectAddress"),
		"protocolSourceASDU":             source("protocolSourceASDU"),
		"protocolSourceCommandDuration":  source("protocolSourceCommandDuration"),
		"protocolSourceCommandUseSBO":    jsmongo.GetBool(tag, "protocolSourceCommandUseSBO", false),
		"pointKey":                       p.id,
		"tag":                            p.name,
		"value":                          num,
		"valueString":                    str,
		"originatorUserName":             c.Cfg.Name,
		"originatorIpAddress":            c.currentEndpoint().String(),
		"timeTag":                        bson.NewDateTimeFromTime(cmd.at),
	}
	if !time.Now().Before(cmd.deadline()) {
		return errLate
	}
	if err := c.Points.Queue(rctx, doc); err != nil {
		return fmt.Errorf("the command could not be queued: %w", err)
	}
	c.secCommand(doc, num, p.dt != payload.String)
	jslog.Log(jslog.LevelBasic, "%s: command queued for %s, value %s", c.Cfg.Name, p.name, str)
	return nil
}

// received is the value for commandsQueue of a metric received for a tag of
// datatype dt, with the conversion factors of the tag.
func received(m *pb.Payload_Metric, dt pb.DataType, k1, k2 float64) (num float64, str string, err error) {
	sent := pb.DataType(m.GetDatatype())
	if sent == payload.Unknown {
		sent = dt
	}
	v := decode(m, sent, time.Time{})
	if v.noData {
		return 0, "", errors.New("the value of the command is not valid")
	}
	if dt == payload.String {
		return v.Num, v.Str, nil
	}
	switch sent {
	case payload.Boolean:
	case payload.Int8, payload.Int16, payload.Int32, payload.Int64, payload.UInt8, payload.UInt16, payload.UInt32,
		payload.UInt64, payload.Float, payload.Double:
	default:
		return 0, "", fmt.Errorf("a value of datatype %s for a tag of datatype %s", sent, dt)
	}
	num = v.Num
	if dt == payload.Boolean {
		if num != 0 && num != 1 {
			return 0, "", errors.New("the value of a digital command must be 0 or 1")
		}
		if k1 == -1 {
			num = 1 - num
		}
		return num, fmt.Sprint(num != 0), nil
	}
	num = num*k1 + k2
	if math.IsNaN(num) || math.IsInf(num, 0) {
		return 0, "", errors.New("the value of the command is not a finite number")
	}
	return num, drv.JSNumberString(num), nil
}
