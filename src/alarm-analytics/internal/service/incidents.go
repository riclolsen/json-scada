/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package service

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"sort"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"

	"alarm-analytics/internal/correlator"
	"alarm-analytics/internal/scada"
	"alarm-analytics/internal/store"
)

const (
	// PollPeriod is the time between two reads of alarmsData.
	PollPeriod = 2 * time.Second
	// overlap is read again in every poll: the processor writes the alarms in
	// batches, not exactly in the order of their times.
	overlap = 3 * time.Second
	// Late alarms, written after a retry, are found by counting: every
	// recountShort in the last minute, every recountLong in the last 15.
	recountShort = 10 * time.Second
	recountLong  = time.Minute
	lateAlarms   = 15 * time.Minute
	// replay is how far back a start reads: an incident takes alarms for up
	// to 2 minutes and late ones for 15 more, and before that the usual alarm
	// rate is needed.
	replay = 40 * time.Minute
	// maxNew is the most new alarms processed in a poll, and in a replay.
	maxNew = 20000
	// maxBehind starts again from the newest alarms when they come faster than
	// they are processed.
	maxBehind       = 5 * time.Minute
	topologyPeriod  = 5 * time.Minute
	pointPeriod     = time.Hour // the attributes of a point are read again
	retentionPeriod = time.Hour
)

// IncidentStatus is what the service tells about the incidents.
type IncidentStatus struct {
	Active       int           // not ended
	Behind       time.Duration // age of the alarms being processed when there are too many
	Models, CIM  int           // points placed by the equipment models and by CIM
	Error        string
	TopologyText string // error of a topology source
}

type alarmRef struct {
	id   bson.ObjectID
	time time.Time
}

type incidentState struct {
	doc  bson.ObjectID
	keep []bson.ObjectID // stored alarms from before the replay
	from time.Time       // begin of the stored incident, with keep
	// absorbed are the documents merged into this one: what an operator took
	// out of them stays out
	absorbed []bson.ObjectID
	open     bool
}

type cachedPoint struct {
	*scada.Point
	key  float64
	read time.Time
}

// Incidents correlates the alarms and keeps alarmIncidents. Its memory can be
// rebuilt at any time from alarmsData.
type Incidents struct {
	m    store.Mongo
	topo siteTopology
	ids  tagIDs

	c      *correlator.Correlator // nil: start from the database
	points map[int]*scada.Point   // shared with c
	cache  map[string]cachedPoint // by tag

	alarms  map[int]alarmRef // by number
	numbers map[bson.ObjectID]int
	next    int
	buckets map[int64]int // known alarms by 10 s of timeTag
	since   time.Time     // begin of the replay
	last    time.Time     // newest alarm read

	states  map[int]*incidentState // by correlator ID
	stored  []store.Incident       // from before the start, to be recognized
	merged  [][2]bson.ObjectID     // to be written
	changed map[int]correlator.Incident
	witness map[bson.ObjectID]bson.ObjectID

	names map[int]string // connections
	conns map[string]int // connection by its name in the status tag
	links map[int]linkState

	topologyAt, shortAt, longAt, retentionAt time.Time

	Status IncidentStatus
}

// NewIncidents prepares the correlation. The first Tick reads the database.
func NewIncidents(m store.Mongo, pg *store.PG) *Incidents {
	ids := tagIDs{}
	return &Incidents{m: m, ids: ids, topo: siteTopology{m: m, pg: pg, ids: ids}, witness: map[bson.ObjectID]bson.ObjectID{}}
}

// Tick reads the new alarms and writes the incidents that changed.
func (s *Incidents) Tick(ctx context.Context, now time.Time) error {
	if now.Sub(s.topologyAt) >= topologyPeriod {
		s.refreshTopology(ctx, now)
	}
	if s.c == nil {
		if err := s.start(ctx, now); err != nil {
			s.c = nil
			return err
		}
	}
	fresh, err := s.read(ctx, s.last.Add(-overlap), time.Time{}, true)
	if err != nil {
		return err
	}
	if err := s.recount(ctx, now); err != nil {
		return err
	}
	s.Status.Behind = 0
	if fresh >= maxNew {
		s.Status.Behind = now.Sub(s.last)
		if s.Status.Behind > maxBehind {
			jslog.Log(jslog.LevelBasic, "Too many alarms to correlate: starting again from the newest ones")
			s.c = nil
			return s.save(ctx, now)
		}
	}
	return s.save(ctx, now)
}

func (s *Incidents) refreshTopology(ctx context.Context, now time.Time) {
	s.topologyAt = now
	changed, errs := s.topo.refresh(ctx)
	if text := errorText(errors.Join(errs...)); text != s.Status.TopologyText {
		s.Status.TopologyText = text
		if text != "" {
			jslog.Log(jslog.LevelBasic, "Topology not complete: %s", text)
		}
	}
	if changed && s.c != nil {
		s.c.SetTopology(s.topo.topology())
	}
	s.Status.Models, s.Status.CIM = s.topo.placed()
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// start builds the memory from the alarms of the last minutes. The same
// alarms give the same incidents, which are recognized by their alarms.
func (s *Incidents) start(ctx context.Context, now time.Time) error {
	from, err := s.m.NewestAlarms(ctx, now.Add(-replay), maxNew-1)
	if err != nil {
		return err
	}
	if s.names, err = s.m.ConnectionNames(ctx); err != nil {
		return err
	}
	s.stored, err = s.m.RecentIncidents(ctx, from.Add(-replay))
	if err != nil {
		return err
	}
	s.points, s.cache = map[int]*scada.Point{}, map[string]cachedPoint{}
	s.alarms, s.numbers, s.buckets = map[int]alarmRef{}, map[bson.ObjectID]int{}, map[int64]int{}
	s.states, s.changed, s.links = map[int]*incidentState{}, map[int]correlator.Incident{}, map[int]linkState{}
	s.merged = nil
	s.c = correlator.New(correlator.Default(), s.topo.topology(), s.points)
	s.setConnections()
	// also those of merged incidents, that are not in s.stored
	removed, err := s.m.RemovedAlarms(ctx, from.Add(-replay))
	if err != nil {
		return err
	}
	for _, id := range removed {
		if _, known := s.numbers[id]; !known {
			s.number(id, time.Time{}) // known: it never joins an incident
		}
	}
	s.since, s.last, s.shortAt, s.longAt = from, from, now, now
	_, err = s.read(ctx, from, time.Time{}, false)
	return err
}

func (s *Incidents) setConnections() {
	s.conns = make(map[string]int, len(s.names))
	for n, name := range s.names {
		s.conns[store.LinkName(name)] = n
	}
}

// linkState is when a connection was lost and when it returned: up is zero
// while it is down.
type linkState struct{ down, up time.Time }

// link takes an alarm of a status tag: its value tells the state. The one that
// a connection raises when it gets online is active until it is lost, which
// raises an inactive one. A site can change this with alarmState.
func (s *Incidents) link(a store.Alarm) {
	conn, ok := s.conns[store.LinkOf(a.Tag)]
	if !ok {
		return
	}
	online := jsmongo.ToFloat(a.Value, 0) != 0
	s.linkChange(conn, online, a.Time)
	// an alarm written inactive has the same time twice
	if end := jsmongo.ToTime(a.Normal); !a.Active && end.After(a.Time) {
		s.linkChange(conn, !online, end)
	}
}

func (s *Incidents) linkChange(conn int, up bool, at time.Time) {
	l, known := s.links[conn]
	switch {
	case known && (at.Before(l.down) || at.Before(l.up)), known && up == !l.up.IsZero():
		return // old, or known already
	case !up:
		l = linkState{down: at}
	case !known:
		// lost some time before. The values of the interrogation come some
		// seconds before the status.
		l = linkState{at.Add(-correlator.Default().Burst), at}
	default:
		l.up = at
	}
	s.links[conn] = l
	s.c.Link(conn, l.down, l.up)
}

func (s *Incidents) number(id bson.ObjectID, at time.Time) int {
	s.next++
	s.numbers[id] = s.next
	s.alarms[s.next] = alarmRef{id, at}
	return s.next
}

func bucket(t time.Time) int64 { return t.Unix() / 10 }

// read gives the new alarms from a time to the correlator, and returns how
// many there were. until ends the period, when not zero. live: the alarms are
// of now, not of a replay, so that the present state of the links is theirs.
func (s *Incidents) read(ctx context.Context, from, until time.Time, live bool) (int, error) {
	var fresh []store.Alarm
	err := s.m.Alarms(ctx, from, func(a store.Alarm) bool {
		if !until.IsZero() && !a.Time.Before(until) {
			return false
		}
		if n, known := s.numbers[a.ID]; !known {
			fresh = append(fresh, a)
		} else if s.alarms[n].time.IsZero() { // removed by an operator before the start
			s.alarms[n] = alarmRef{a.ID, a.Time}
			s.buckets[bucket(a.Time)]++
		}
		return len(fresh) < maxNew
	})
	if err != nil {
		return 0, err
	}
	if len(fresh) == 0 {
		return 0, nil
	}
	if err := s.readPoints(ctx, fresh); err != nil {
		return 0, err
	}
	if live {
		if err := s.checkLinks(ctx, fresh); err != nil {
			return 0, err
		}
	}
	for _, a := range fresh {
		n := s.number(a.ID, a.Time)
		s.buckets[bucket(a.Time)]++
		if a.Time.After(s.last) {
			s.last = a.Time
		}
		if store.LinkOf(a.Tag) != "" {
			s.link(a)
		}
		ok, _ := a.SourceOK.(bool)
		s.c.Add([]scada.Alarm{{ID: n, Point: s.ids.id(a.Tag), Time: a.Time, Source: jsmongo.ToTime(a.Source), SourceOK: ok,
			Value: jsmongo.ToFloat(a.Value, 0), Active: a.Active}})
	}
	return len(fresh), nil
}

// readPoints reads the attributes of the points that are new or old in the
// cache.
func (s *Incidents) readPoints(ctx context.Context, alarms []store.Alarm) error {
	want := map[float64]string{}
	for _, a := range alarms {
		if p, ok := s.cache[a.Tag]; !ok || a.Time.Sub(p.read) > pointPeriod {
			want[jsmongo.ToFloat(a.Key, 0)] = a.Tag
		}
	}
	if len(want) == 0 {
		return nil
	}
	keys := make([]float64, 0, len(want))
	for k := range want {
		keys = append(keys, k)
	}
	found, err := s.m.AlarmPoints(ctx, keys)
	if err != nil {
		return err
	}
	for key, tag := range want {
		p := found[key]
		if p == nil || p.Tag != tag {
			continue // removed or renamed: its alarms stay as rows
		}
		p.ID = s.ids.id(tag)
		s.points[p.ID] = p
		s.cache[tag] = cachedPoint{p, key, alarms[len(alarms)-1].Time}
	}
	return nil
}

// checkLinks reads the state of the connections that sent alarms without a
// trusted source time: only for these it matters. After a start the alarm of
// the loss can be older than those read again.
func (s *Incidents) checkLinks(ctx context.Context, alarms []store.Alarm) error {
	tags := map[string]int{}
	for _, a := range alarms {
		if ok, _ := a.SourceOK.(bool); ok {
			continue
		}
		if p := s.cache[a.Tag].Point; p != nil && s.names[p.Connection] != "" {
			tags[store.LinkTag(s.names[p.Connection])] = p.Connection
		}
	}
	if len(tags) == 0 {
		return nil
	}
	states, err := s.m.LinkStates(ctx, slices.Sorted(maps.Keys(tags)))
	for tag, l := range states {
		s.linkChange(tags[tag], l.Up, l.Since)
	}
	return err
}

// recount looks for alarms that were written late, with an old time.
func (s *Incidents) recount(ctx context.Context, now time.Time) error {
	period := time.Duration(0)
	if now.Sub(s.longAt) >= recountLong {
		period, s.longAt, s.shortAt = lateAlarms, now, now
	} else if now.Sub(s.shortAt) >= recountShort {
		period, s.shortAt = time.Minute, now
	} else {
		return nil
	}
	// the first and the last 10 s are not complete
	first, end := max(bucket(now.Add(-period)), bucket(s.since)+1), bucket(s.last.Add(-overlap))
	if first >= end {
		return nil
	}
	known := 0
	for b := first; b < end; b++ {
		known += s.buckets[b]
	}
	from, until := time.Unix(first*10, 0), time.Unix(end*10, 0)
	n, err := s.m.CountAlarms(ctx, from, until)
	if err != nil || n <= known {
		return err
	}
	_, err = s.read(ctx, from, until, true)
	return err
}

// save writes the incidents that changed, and does the periodic work.
func (s *Incidents) save(ctx context.Context, now time.Time) error {
	if s.c == nil {
		return nil
	}
	changed, merges := s.c.Changes(now)
	for _, in := range changed {
		s.changed[in.ID] = in
	}
	for _, m := range merges {
		s.merge(m[0], m[1])
	}
	for _, in := range s.sorted() {
		st := s.states[in.ID]
		if st == nil && len(in.Alarms) == 0 { // only points that repeat
			delete(s.changed, in.ID)
			continue
		}
		if st == nil || len(s.stored) > 0 {
			st = s.recognize(in, st)
			s.states[in.ID] = st
		}
		st.open = !in.Closed
		doc := s.document(in, st)
		if len(st.absorbed) > 0 {
			var err error
			if doc.Removed, err = s.m.RemovedFrom(ctx, st.absorbed); err != nil {
				return err
			}
		}
		if err := s.m.SaveIncident(ctx, doc); err != nil {
			return err // written in the next poll
		}
		delete(s.changed, in.ID)
	}
	for len(s.merged) > 0 {
		if err := s.m.MergeIncident(ctx, s.merged[0][0], s.merged[0][1]); err != nil {
			return err
		}
		s.merged = s.merged[1:]
	}
	if s.shortAt.Equal(now) {
		return s.maintain(ctx, now)
	}
	return nil
}

func (s *Incidents) sorted() []correlator.Incident {
	out := make([]correlator.Incident, 0, len(s.changed))
	for _, in := range s.changed {
		out = append(out, in)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// merge follows a merge of two groups. Only one of them can be known.
func (s *Incidents) merge(from, into int) {
	delete(s.changed, from)
	old := s.states[from]
	if old == nil {
		return
	}
	delete(s.states, from)
	st := s.states[into]
	if st == nil {
		s.states[into] = old
		return
	}
	s.merged = append(s.merged, [2]bson.ObjectID{old.doc, st.doc})
	st.keep = append(st.keep, old.keep...)
	st.absorbed = append(append(st.absorbed, old.doc), old.absorbed...)
	if !old.from.IsZero() && (st.from.IsZero() || old.from.Before(st.from)) {
		st.from = old.from
	}
}

// recognize finds the documents of an incident among those from before the
// start: it holds at least half of their alarms. st is nil for a new one. A new incident gets the id of its first alarm, so that two nodes
// that work at the same time during a takeover write the same document.
func (s *Incidents) recognize(in correlator.Incident, st *incidentState) *incidentState {
	found := st != nil
	if !found {
		st = &incidentState{doc: s.alarms[slices.Min(in.Alarms)].id}
	}
	mine := make(map[bson.ObjectID]bool, len(in.Alarms))
	for _, a := range in.Alarms {
		mine[s.alarms[a].id] = true
	}
	rest := s.stored[:0]
	for _, d := range s.stored {
		shared, known := 0, 0
		for _, id := range d.AlarmIDs {
			if _, ok := s.numbers[id]; ok {
				known++
			}
			if mine[id] {
				shared++
			}
		}
		if shared == 0 || 2*shared < known {
			rest = append(rest, d)
			continue
		}
		if found { // two stored ones are now one
			s.merged = append(s.merged, [2]bson.ObjectID{d.ID, st.doc})
			st.absorbed = append(st.absorbed, d.ID)
		} else {
			st.doc, found = d.ID, true
		}
		for _, id := range d.AlarmIDs {
			if _, ok := s.numbers[id]; !ok { // from before the replay
				st.keep = append(st.keep, id)
				if st.from.IsZero() || d.TimeBegin.Before(st.from) {
					st.from = d.TimeBegin
				}
			}
		}
	}
	s.stored = rest
	return st
}

// document describes an incident for the viewers.
func (s *Incidents) document(in correlator.Incident, st *incidentState) store.Incident {
	d := store.Incident{ID: st.doc, Status: store.IncidentClosed, Kind: store.KindEvent, TimeBegin: in.Begin, TimeLast: in.Last,
		MayHoldOthers: in.Flood, EngineVersion: Version, HighestPriority: 100,
		Group1List: []string{}, Stations: []store.Station{}, Causes: []store.Cause{}, ProtectionPoints: []float64{}, BreakerPoints: []float64{}}
	if !in.Closed {
		d.Status = store.IncidentOpen
	}
	if !st.from.IsZero() && st.from.Before(d.TimeBegin) {
		d.TimeBegin = st.from
	}
	d.AlarmIDs = append(d.AlarmIDs, st.keep...)
	alarms := slices.Clone(in.Alarms)
	slices.Sort(alarms)
	for _, a := range alarms {
		if r, ok := s.alarms[a]; ok {
			d.AlarmIDs = append(d.AlarmIDs, r.id)
		}
	}
	areas := map[[2]string]int{}
	stations := map[string]*store.Station{}
	for i, id := range in.Points {
		p, n := s.points[id], float64(in.Counts[i])
		st := stations[p.Group1]
		if st == nil {
			st = &store.Station{Group1: p.Group1}
			stations[p.Group1] = st
		}
		areas[[2]string{p.Group1, p.Group2}]++
		d.HighestPriority = min(d.HighestPriority, float64(p.Priority))
		switch correlator.KindOf(p) {
		case "protectionStarted", "protectionOperated":
			st.Protection += n
			d.ProtectionPoints = append(d.ProtectionPoints, s.cache[p.Tag].key)
		case "breakerChange":
			st.Breakers += n
			d.BreakerPoints = append(d.BreakerPoints, s.cache[p.Tag].key)
		case "limitAlarm":
			st.Limits += n
		default:
			st.Others += n
		}
	}
	for g := range stations {
		d.Group1List = append(d.Group1List, g)
	}
	sort.Strings(d.Group1List)
	for _, g := range d.Group1List {
		d.Stations = append(d.Stations, *stations[g])
	}
	if len(st.keep) > 0 && len(d.Stations) > 0 { // their kind is no longer known
		d.Stations[0].Others += float64(len(st.keep))
	}
	for _, c := range in.Causes {
		p := s.points[c.Point]
		x := store.Cause{PointKey: s.cache[p.Tag].key, Tag: p.Tag, Description: p.Description, Group1: p.Group1,
			Confidence: c.Confidence, Explains: float64(c.Above), Reasons: []store.Reason{}}
		for _, r := range c.Reasons {
			x.Reasons = append(x.Reasons, store.Reason{Code: r.Code, N: float64(r.N), Of: float64(r.Of)})
		}
		d.Causes = append(d.Causes, x)
	}
	// where: the place of the cause, else the one with the most points
	where, most := [2]string{}, 0
	for a, n := range areas {
		if n > most || n == most && cmp.Compare(a[0]+a[1], where[0]+where[1]) < 0 {
			where, most = a, n
		}
	}
	if len(in.Causes) > 0 {
		p := s.points[in.Causes[0].Point]
		where = [2]string{p.Group1, p.Group2}
	}
	d.Title = where[0]
	if where[1] != "" {
		d.Title += " / " + where[1]
	}
	if in.Burst {
		d.Kind, d.Connection = store.KindReconnection, s.names[in.Connected]
		d.Title = "Changes found after reconnection of " + d.Connection
	}
	return d
}

// maintain does what is not needed in every poll.
func (s *Incidents) maintain(ctx context.Context, now time.Time) error {
	removed, err := s.m.RemovedAlarms(ctx, now.Add(-2*replay))
	if err != nil {
		return err
	}
	for _, id := range removed {
		if n, ok := s.numbers[id]; ok {
			s.c.Remove(n)
		}
	}
	if !s.longAt.Equal(now) {
		return nil
	}

	if s.names, err = s.m.ConnectionNames(ctx); err != nil {
		return err
	}
	s.setConnections()
	open := map[bson.ObjectID]bool{}
	for _, st := range s.states {
		open[st.doc] = open[st.doc] || st.open
	}
	if s.Status.Active, err = s.m.EndIncidents(ctx, s.witness, func(id bson.ObjectID) bool { return open[id] }); err != nil {
		return err
	}
	s.forget(now)
	if now.Sub(s.retentionAt) >= retentionPeriod {
		if err := s.m.DeleteOldIncidents(ctx, now); err != nil {
			return err
		}
		s.retentionAt = now
	}
	return nil
}

// forget drops what no later alarm needs.
func (s *Incidents) forget(now time.Time) {
	before := now // the next polls read from the last alarm
	if s.last.Before(before) {
		before = s.last
	}
	before = before.Add(-lateAlarms - 5*time.Minute)
	s.c.Prune(now, before)
	holds := s.c.Holds()
	for n, a := range s.alarms {
		if a.time.Before(before) && !holds[n] && !a.time.IsZero() {
			delete(s.alarms, n)
			delete(s.numbers, a.id)
		}
	}
	for b := range s.buckets {
		if b < bucket(before) {
			delete(s.buckets, b)
		}
	}
	live := s.c.Live()
	for id := range s.states {
		if !live[id] {
			delete(s.states, id)
			delete(s.changed, id)
		}
	}
	s.stored = slices.DeleteFunc(s.stored, func(d store.Incident) bool { return now.Sub(d.TimeLast) > 2*replay })
}
