/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package service runs the analytics: it connects the pure logic with the
// databases. See ../../README.md.
package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	"go.mongodb.org/mongo-driver/v2/bson"

	"alarm-analytics/internal/chatter"
	"alarm-analytics/internal/scada"
	"alarm-analytics/internal/store"
)

const (
	// TickPeriod is the period of the detection.
	TickPeriod = 10 * time.Second
	// syncPeriod is how often the policies and the entries are read.
	syncPeriod = 30 * time.Second
	// renewBefore is how long before their end the entries are renewed.
	renewBefore = 20 * time.Minute
	// settleRows is how far behind the newest row the detection stays, so
	// that the rows before it have all been loaded.
	settleRows = 3 * time.Second
	// idleRows is how long the detection waits for a newer row.
	idleRows = time.Minute
	// maxSpan limits the rows of one query, and maxLag the time it can fall
	// behind before the oldest rows are skipped.
	maxSpan = time.Minute
	maxLag  = 10 * time.Minute

	attributesAge = 5 * time.Minute
	inputsAge     = 10 * time.Minute
	// statsAge is how long the counters of a driver that does not write
	// new ones are believed.
	statsAge    = 45 * time.Second
	reviewAfter = 24 * time.Hour
	// leaveAlone is how long automation does not touch a point that a person
	// released.
	leaveAlone = time.Hour

	// BudgetTag is the system point that alarms when a connection has too
	// many chattering points.
	BudgetTag = "_System.AlarmAnalytics.ChatterBudget"
	budgetKey = -100.0
	// budgetHold is how long the point stays on after the last report.
	budgetHold = 15 * time.Minute
)

type attributes struct {
	point *scada.Point
	doc   map[string]any
	at    time.Time
}

type statsTime struct{ stats, seen time.Time }

// Chatter is the chatter control of one activation of the node: a new one
// starts from the database.
type Chatter struct {
	DB store.Mongo
	PG *store.PG

	ctl      *chatter.Controller
	det      *chatter.Detector
	settings store.Settings
	entries  map[int]store.Entry // what the database has, by internal id
	conns    map[int]store.Connection
	sizes    map[int]int

	ids  map[string]int // internal id of every tag seen in hist
	tags []string
	attr map[int]attributes

	calcInputs map[float64]bool
	inputTags  map[string]bool
	inputsAt   time.Time

	syncedAt, reviewedAt time.Time
	rowsTo               time.Time // rows read until here
	traffic              chatter.Traffic
	statsAt              map[int]statsTime // last stats of each connection
	recheck              []store.Entry
	budgetAt             time.Time
	budgetOn             bool

	Status Status
}

// Status is written to the stats of the instance.
type Status struct {
	Lag                 time.Duration
	Error               string
	Throttled, Shelved  int
	ScanOff             int // only persons stop a scan
	Manual, NeedsReview int
}

// NewChatter creates the chatter control.
func NewChatter(db store.Mongo, pg *store.PG) *Chatter {
	c := &Chatter{DB: db, PG: pg, entries: map[int]store.Entry{}, sizes: map[int]int{}, ids: map[string]int{},
		attr: map[int]attributes{}, statsAt: map[int]statsTime{}, det: chatter.NewDetector(chatter.DefaultRule())}
	c.ctl = chatter.New(chatter.Site{
		Point:  func(id int) *scada.Point { return c.attr[id].point },
		Policy: func(p *scada.Point) chatter.Config { return c.settings.Policies.For(p, c.settings.Site) },
		Size:   func(conn int) int { return c.sizes[conn] },
		Gate:   func(conn int) bool { return c.conns[conn].Gate },
	})
	return c
}

func (c *Chatter) id(tag string) int {
	id, ok := c.ids[tag]
	if !ok {
		c.tags = append(c.tags, tag)
		id = len(c.tags)
		c.ids[tag] = id
	}
	return id
}

func (c *Chatter) tag(id int) string { return c.tags[id-1] }

// Tick does one cycle. An error of a part is reported and does not stop the
// others.
func (c *Chatter) Tick(ctx context.Context, now time.Time) error {
	first := c.syncedAt.IsZero()
	if now.Sub(c.syncedAt) >= syncPeriod {
		if err := c.sync(ctx, now); err != nil {
			return fmt.Errorf("reading the entries and policies: %w", err)
		}
		c.syncedAt = now
	}
	var errs []error
	changed := map[store.Instance]bool{}
	found, moved, err := c.detect(ctx, now)
	if err != nil {
		errs = append(errs, fmt.Errorf("detection: %w", err))
	}
	if len(found) > 0 || len(c.entries) > 0 {
		if c.conns, err = c.DB.Connections(ctx); err != nil {
			return errors.Join(append(errs, fmt.Errorf("reading the connections: %w", err))...)
		}
		if first {
			// a revision may be missing if the service stopped at the wrong
			// moment
			for _, e := range c.entries {
				changed[c.conns[int(e.Connection)].Instance] = true
			}
		}
	}
	found, err = c.know(ctx, now, found)
	if err != nil {
		// without the attributes a protected point cannot be told apart
		errs, found = append(errs, fmt.Errorf("point attributes: %w", err)), nil
	}

	errs = append(errs, c.finish(ctx, now, changed))
	for _, a := range c.ctl.Tick(now, found, c.changes(now, moved)) {
		if err := c.apply(ctx, now, a, changed); err != nil {
			errs = append(errs, fmt.Errorf("%s %s: %w", a.Kind, c.tag(a.Point), err))
			c.syncedAt = time.Time{}.Add(1) // read the database again before going on
		}
	}
	errs = append(errs, c.renew(ctx, now, changed), c.review(ctx, now), c.budget(ctx, now))
	delete(changed, store.Instance{})
	if len(changed) > 0 {
		errs = append(errs, c.DB.Bump(ctx, changed))
	}
	c.count()
	return errors.Join(errs...)
}

// sync reads the policies and the entries, where persons may have changed
// something.
func (c *Chatter) sync(ctx context.Context, now time.Time) error {
	settings, err := c.DB.Settings(ctx)
	if err != nil {
		return err
	}
	docs, err := c.DB.Entries(ctx)
	if err != nil {
		return err
	}
	c.settings = settings
	c.det.SetRule(settings.Policies.Widest(settings.Site))
	old := c.entries
	c.entries = make(map[int]store.Entry, len(docs))
	for _, e := range docs {
		id := c.id(e.Tag)
		c.entries[id] = e
		c.ctl.Restore(now, chatter.Suppression{Point: id, Level: chatter.Level(e.Level), Since: e.Since, Until: e.Until,
			Interval: time.Duration(e.IntervalSeconds * float64(time.Second)), Manual: !e.Auto(), Hold: e.OperatorSet})
	}
	for id := range old {
		if _, ok := c.entries[id]; !ok {
			c.ctl.Forget(now, id, leaveAlone) // a person released it
		}
	}
	return nil
}

// detect reads the rows that arrived since the last cycle. moved are the
// changes of every point in them.
func (c *Chatter) detect(ctx context.Context, now time.Time) (found []chatter.Detection, moved map[int]int, err error) {
	if c.PG == nil {
		return nil, nil, nil
	}
	if c.rowsTo.IsZero() || now.Sub(c.rowsTo) > maxLag {
		c.rowsTo = now.Add(-maxSpan)
	}
	latest, err := c.PG.Latest(ctx, c.rowsTo)
	if err != nil {
		return nil, nil, err
	}
	to := now.Add(-idleRows)
	if t := latest.Add(-settleRows); t.After(to) {
		to = t
	}
	if limit := c.rowsTo.Add(maxSpan); to.After(limit) {
		to = limit
	}
	moved = map[int]int{}
	var batches []chatter.Batch
	if to.After(c.rowsTo) {
		rows, err := c.PG.Batches(ctx, c.rowsTo, to)
		if err != nil {
			return nil, nil, err
		}
		c.rowsTo = to
		batches = make([]chatter.Batch, len(rows))
		for i, b := range rows {
			b.Point = c.id(b.Tag)
			batches[i] = b.Batch
			moved[b.Point] = b.Changes
		}
	}
	c.Status.Lag = now.Sub(c.rowsTo)
	return c.det.Add(now, batches), moved, nil
}

// know reads the attributes of the points that matter: the detected ones and
// the suppressed ones. Points of the service itself are left out.
func (c *Chatter) know(ctx context.Context, now time.Time, found []chatter.Detection) ([]chatter.Detection, error) {
	var missing []string
	asked := map[int]bool{}
	need := func(id int) {
		if a, ok := c.attr[id]; !asked[id] && (!ok || now.Sub(a.at) > attributesAge) {
			asked[id] = true
			missing = append(missing, c.tag(id))
		}
	}
	for _, d := range found {
		need(d.Point)
	}
	for id := range c.entries {
		need(id)
	}
	if len(missing) == 0 {
		return found, nil
	}
	if c.PG == nil {
		return nil, nil
	}
	docs, err := c.PG.Attributes(ctx, missing)
	if err == nil {
		err = c.readInputs(ctx, now)
	}
	if err != nil {
		return nil, err // what is known stays in use
	}
	for _, tag := range missing {
		doc := docs[tag]
		if doc == nil {
			c.attr[c.id(tag)] = attributes{at: now} // it does not exist
			continue
		}
		p := c.point(tag, doc)
		if _, ok := c.sizes[p.Connection]; !ok && p.Protect == "" {
			n, err := c.DB.ConnectionSize(ctx, p.Connection)
			if err != nil {
				return nil, err
			}
			c.sizes[p.Connection] = n
		}
		c.attr[c.id(tag)] = attributes{point: p, doc: doc, at: now}
	}
	return found, nil
}

// readInputs reads which points are used by calculations, soft-PLC projects
// and CIM-EMS bindings.
func (c *Chatter) readInputs(ctx context.Context, now time.Time) error {
	if !c.inputsAt.IsZero() && now.Sub(c.inputsAt) < inputsAge {
		return nil
	}
	calc, err := c.PG.CalculationInputs(ctx)
	if err != nil {
		return err
	}
	tags, err := c.DB.InputTags(ctx)
	if err != nil {
		return err
	}
	c.calcInputs, c.inputTags, c.inputsAt = calc, tags, now
	c.sizes = map[int]int{}
	return nil
}

func (c *Chatter) point(tag string, d bson.M) *scada.Point {
	num := func(k string, def float64) float64 { return jsmongo.GetDouble(d, k, def) }
	dest, _ := d["protocolDestinations"].([]any)
	p := &scada.Point{ID: c.id(tag), Tag: tag, Group1: jsmongo.GetString(d, "group1", ""),
		Digital: jsmongo.GetString(d, "type", "") == "digital", Priority: int(num("priority", 0)),
		IsEvent: jsmongo.GetBool(d, "isEvent", false), HasCommand: num("commandOfSupervised", 0) != 0,
		Forwarded: len(dest) > 0, Input: c.calcInputs[num("_id", 0)] || c.inputTags[tag],
		Connection:   int(num("protocolSourceConnectionNumber", 0)),
		InvalidAfter: int(num("invalidDetectTimeout", 0))}
	switch {
	case strings.HasPrefix(tag, "_System."):
		p.Protect = "system point"
	case jsmongo.GetString(d, "origin", "") != "supervised":
		p.Protect = "not acquired by a driver"
	case chatter.MatchTag(c.settings.ProtectedTags, tag):
		p.Protect = "in the protected list"
	}
	return p
}

// changes gives the controller the traffic of the suppressed points: counted
// by the driver gates, or in hist where the driver has none.
func (c *Chatter) changes(now time.Time, moved map[int]int) map[int]int {
	counts := map[int]jsscan.Count{}
	fresh := map[int]bool{}
	for n, conn := range c.conns {
		// drivers write their stats at their own pace: only the age tells
		// that one is down. Both times are of this node's clock.
		if old, ok := c.statsAt[n]; !ok || !conn.Stats.Equal(old.stats) {
			c.statsAt[n] = statsTime{conn.Stats, now}
		}
		fresh[n] = now.Sub(c.statsAt[n].seen) < statsAge
	}
	out := map[int]int{}
	for id, e := range c.entries {
		conn := c.conns[int(e.Connection)]
		if !conn.Gate {
			if moved != nil {
				out[id] = moved[id]
			}
			continue
		}
		// a driver that is down says nothing about the point
		if n, ok := conn.Traffic[e.Key]; ok && fresh[int(e.Connection)] {
			counts[id] = n
		}
	}
	for id, n := range c.traffic.Changes(counts) {
		out[id] = n
	}
	return out
}

// finish ends what was interrupted, and the entries of persons whose time is
// over.
func (c *Chatter) finish(ctx context.Context, now time.Time, changed map[store.Instance]bool) error {
	var errs []error
	for _, e := range c.recheck {
		if _, err := c.DB.Recheck(ctx, e); err != nil {
			errs = append(errs, err)
		}
	}
	c.recheck = nil
	for id, e := range c.entries {
		by, reason := store.AutoUser, ""
		switch {
		case e.Releasing != nil:
			by, reason = e.Releasing.By, e.Releasing.Reason
		case !now.Before(e.Until):
			reason = "time is over"
		case c.gone(id):
			reason = "the point does not exist"
		case e.Applying:
			err := c.DB.FinishShelve(ctx, &e)
			if errors.Is(err, store.ErrTaken) {
				c.syncedAt = time.Time{}.Add(1)
				continue
			}
			c.entries[id] = e
			errs = append(errs, err)
			continue
		default:
			continue
		}
		errs = append(errs, c.release(ctx, now, id, by, reason, changed))
	}
	return errors.Join(errs...)
}

// gone reports whether the attributes were read and the point was not there.
func (c *Chatter) gone(id int) bool {
	a, ok := c.attr[id]
	return ok && a.point == nil && c.PG != nil
}

func (c *Chatter) release(ctx context.Context, now time.Time, id int, by, reason string, changed map[store.Instance]bool) error {
	e := c.entries[id]
	raised, err := c.DB.Release(ctx, e, by, reason)
	if errors.Is(err, store.ErrTaken) {
		c.syncedAt = time.Time{}.Add(1)
		return nil
	}
	if err != nil {
		return err
	}
	if e.SetAlarmDisabled && e.Releasing == nil {
		// once more in the next cycle: the processor may have been handling
		// a change with the alarms still disabled
		e.Releasing = &store.Release{ID: bson.NewObjectID()}
		c.recheck = append(c.recheck, e)
	}
	delete(c.entries, id)
	c.ctl.Forget(now, id, 0)
	changed[c.conns[int(e.Connection)].Instance] = true
	n := c.conns[int(e.Connection)].Traffic[e.Key]
	jslog.Log(jslog.LevelBasic, "Chatter - Released %s: %s", e.Tag, reason)
	return c.DB.LogAction(ctx, bson.M{"pointKey": e.Key, "tag": e.Tag, "group1": e.Group1,
		"protocolSourceConnectionNumber": e.Connection, "action": "release", "level": e.Level, "reason": reason,
		"policy": e.Policy, "by": by, "observed": false, "timeTag": now, "since": e.Since,
		"changes": float64(n.Changes), "discarded": float64(n.Discarded), "alarmRaised": raised})
}

// apply carries out a decision of the controller.
func (c *Chatter) apply(ctx context.Context, now time.Time, a chatter.Action, changed map[store.Instance]bool) error {
	at := c.attr[a.Point]
	if at.point == nil {
		return nil
	}
	cfg := c.settings.Policies.For(at.point, c.settings.Site)
	if a.Reason == chatter.ReasonBudget && !a.Observed && cfg.Mode == chatter.Enforce {
		c.budgetAt = now
	}
	if !a.Observed && a.Kind != chatter.ActionReport {
		if a.Kind == chatter.ActionRelease {
			if _, ok := c.entries[a.Point]; !ok {
				return nil
			}
			return c.release(ctx, now, a.Point, store.AutoUser, a.Reason, changed)
		}
		s := c.ctl.Open()[a.Point]
		e, exists := c.entries[a.Point]
		if !exists {
			e = store.Entry{Key: jsmongo.GetDouble(at.doc, "_id", 0), Tag: at.point.Tag, Group1: at.point.Group1,
				Description: jsmongo.GetString(at.doc, "description", ""), Type: jsmongo.GetString(at.doc, "type", ""),
				Connection:    float64(at.point.Connection),
				CommonAddress: at.doc["protocolSourceCommonAddress"], ObjectAddress: at.doc["protocolSourceObjectAddress"],
				ScanMode: "throttled", By: store.AutoUser, Reason: "chattering", Policy: cfg.Policy, Since: now}
		}
		e.Level, e.IntervalSeconds, e.Until, e.Changes = float64(s.Level), s.Interval.Seconds(), s.Until, float64(a.Changes)
		var err error
		if a.Kind == chatter.ActionThrottle {
			err = c.DB.Throttle(ctx, e)
		} else {
			e, err = c.DB.Shelve(ctx, e, !exists)
		}
		if err != nil {
			c.ctl.Forget(now, a.Point, 0)
			if errors.Is(err, store.ErrTaken) || errors.Is(err, store.ErrNoPoint) {
				c.syncedAt = time.Time{}.Add(1)
				return nil
			}
			return err
		}
		c.entries[a.Point] = e
		changed[c.conns[at.point.Connection].Instance] = true
	}
	level := map[chatter.ActionKind]float64{chatter.ActionThrottle: 1, chatter.ActionShelve: 2}[a.Kind]
	reason := a.Reason
	if reason == "" {
		reason = "chattering"
	}
	would := ""
	if a.Observed {
		would = " (observed only)"
	}
	jslog.Log(jslog.LevelBasic, "Chatter - %s %s: %s, %d changes%s", a.Kind, at.point.Tag, reason, a.Changes, would)
	return c.DB.LogAction(ctx, bson.M{"pointKey": jsmongo.GetDouble(at.doc, "_id", 0), "tag": at.point.Tag,
		"group1": at.point.Group1, "protocolSourceConnectionNumber": float64(at.point.Connection),
		"action": string(a.Kind), "level": level, "reason": reason, "policy": cfg.Policy, "by": store.AutoUser,
		"observed": a.Observed, "timeTag": now, "changes": float64(a.Changes)})
}

// renew moves the end of the automatic entries, all together and only when
// one of them is near.
func (c *Chatter) renew(ctx context.Context, now time.Time, changed map[store.Instance]bool) error {
	near := false
	var keys []float64
	for _, e := range c.entries {
		if e.Auto() && e.Releasing == nil {
			keys = append(keys, e.Key)
			near = near || e.Until.Sub(now) < renewBefore
		}
	}
	if !near {
		return nil
	}
	until := now.Add(c.settings.Site.Expiry)
	if err := c.DB.Renew(ctx, keys, until); err != nil {
		return err
	}
	for id, e := range c.entries {
		if e.Auto() && e.Releasing == nil {
			e.Until = until
			c.entries[id] = e
			changed[c.conns[int(e.Connection)].Instance] = true
		}
	}
	return nil
}

// review marks the entries that last too long, and writes them to the log
// once a day.
func (c *Chatter) review(ctx context.Context, now time.Time) error {
	if now.Sub(c.reviewedAt) < reviewAfter && !c.newReview(now) {
		return nil
	}
	daily := now.Sub(c.reviewedAt) >= reviewAfter
	var errs []error
	for id, e := range c.entries {
		if !e.Auto() || e.Level < 2 || now.Sub(e.Since) < reviewAfter || (e.NeedsReview && !daily) {
			continue
		}
		if !e.NeedsReview {
			e.NeedsReview = true
			errs = append(errs, c.DB.MarkReview(ctx, e.Key))
			c.entries[id] = e
		}
		errs = append(errs, c.DB.LogAction(ctx, bson.M{"pointKey": e.Key, "tag": e.Tag, "group1": e.Group1,
			"protocolSourceConnectionNumber": e.Connection, "action": "review", "level": e.Level,
			"reason": "shelved for more than a day", "policy": e.Policy, "by": store.AutoUser, "observed": false,
			"timeTag": now, "since": e.Since}))
	}
	if daily {
		c.reviewedAt = now
	}
	return errors.Join(errs...)
}

func (c *Chatter) newReview(now time.Time) bool {
	for _, e := range c.entries {
		if e.Auto() && e.Level >= 2 && !e.NeedsReview && now.Sub(e.Since) >= reviewAfter {
			return true
		}
	}
	return false
}

// budget keeps the system point of the connections with too many chattering
// points.
func (c *Chatter) budget(ctx context.Context, now time.Time) error {
	on := !c.budgetAt.IsZero() && now.Sub(c.budgetAt) < budgetHold
	if on == c.budgetOn {
		return nil
	}
	if err := c.DB.SetSystemPoint(ctx, BudgetTag, on); err != nil {
		return err
	}
	c.budgetOn = on
	return nil
}

func (c *Chatter) count() {
	s := &c.Status
	s.Throttled, s.Shelved, s.ScanOff, s.Manual, s.NeedsReview = 0, 0, 0, 0, 0
	for _, e := range c.entries {
		switch {
		case e.ScanMode == jsscan.ModeOff:
			s.ScanOff++
		case e.Level >= 2:
			s.Shelved++
		default:
			s.Throttled++
		}
		if !e.Auto() {
			s.Manual++
		}
		if e.NeedsReview {
			s.NeedsReview++
		}
	}
}
