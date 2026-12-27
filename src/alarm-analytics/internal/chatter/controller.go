package chatter

import (
	"sort"
	"time"

	"alarm-analytics/internal/scada"
)

// Mode is what a policy allows.
type Mode string

// Policy modes.
const (
	Off     Mode = "off"
	Observe Mode = "observe"
	Enforce Mode = "enforce"
)

// Level is how much a point is suppressed.
type Level int

// Suppression levels. Level 3, scan off, is never automatic.
const (
	Normal Level = iota
	Throttled
	Shelved
)

// Config holds the thresholds of sections 3.4 and 4 of the plan, as one
// policy sets them.
type Config struct {
	Policy   string // name of the policy, "" for the built-in one
	Mode     Mode
	MaxLevel Level
	Rule     Rule
	Throttle time.Duration // interval at level 1
	Shelve   time.Duration // interval at level 2
	// ShelveAfter is how long a point may go on chattering at level 1.
	ShelveAfter time.Duration
	Quiet       time.Duration // release after this time without traffic
	// AnalogQuiet is the traffic of a quiet analog point, in changes per
	// minute. A digital point is quiet with at most one change in Quiet.
	AnalogQuiet      int
	Expiry           time.Duration // the driver drops an entry that is not renewed
	BudgetShare      float64       // largest share of the points of a connection to shelve
	BudgetPoints     int           // and at least this many
	ProtectForwarded bool          // points sent to other control centres are protected
}

// DefaultConfig is the built-in configuration.
func DefaultConfig() Config {
	return Config{Mode: Observe, MaxLevel: Shelved, Rule: DefaultRule(), Throttle: 10 * time.Second, Shelve: time.Minute,
		ShelveAfter: 2 * time.Minute, Quiet: 10 * time.Minute, AnalogQuiet: 20, Expiry: 30 * time.Minute,
		BudgetShare: 0.02, BudgetPoints: 5}
}

// Protected reports whether automation must leave the point alone, and why.
func (c Config) Protected(p *scada.Point) (bool, string) {
	switch {
	case p.Protect != "":
		return true, p.Protect
	case p.Priority == 0:
		return true, "priority 0"
	case p.Digital && p.IsEvent:
		return true, "protection event"
	case p.HasCommand:
		return true, "has a command"
	case p.Input:
		return true, "input of a calculation"
	case c.ProtectForwarded && p.Forwarded:
		return true, "sent to another control centre"
	}
	return false, ""
}

// exceeded applies the thresholds of the policy to a detection.
func (c Config) exceeded(p *scada.Point, d Detection) bool {
	changes, turns := d.Within(c.Rule.Window)
	if p.Digital {
		return changes > c.Rule.Digital
	}
	return changes > c.Rule.Analog && float64(turns) >= c.Rule.Turns*float64(changes)
}

// Suppression is a document of pointSuppressions.
type Suppression struct {
	Point    int
	Level    Level
	Interval time.Duration
	Since    time.Time
	Until    time.Time
	Observed bool // policy observe: nothing is applied
	// Manual is an entry of a person. The controller leaves the point alone.
	Manual bool
	// Hold keeps the level: an operator changed alarmDisabled meanwhile.
	Hold bool

	raised  time.Time
	quiet   time.Time // quiet since
	changes int       // since quiet
	active  int       // changes since the level was raised
	minute  time.Time // start of the current minute of an analog point
}

// ActionKind is a step the service must carry out.
type ActionKind string

// Actions.
const (
	ActionThrottle ActionKind = "throttle"
	ActionShelve   ActionKind = "shelve" // also sets alarmDisabled
	ActionRelease  ActionKind = "release"
	ActionReport   ActionKind = "report" // protected point, or budget reached
)

// ReasonBudget is the reason of the report of a connection with too many
// chattering points.
const ReasonBudget = "too many chattering points on the connection"

// reportEvery limits the reports of one point.
const reportEvery = time.Hour

// Action is a decision.
type Action struct {
	Kind     ActionKind
	Point    int
	Reason   string
	Observed bool
	From     Level
	Changes  int // in the window, at the detection
}

// Site is what the controller asks about the points.
type Site struct {
	Point  func(id int) *scada.Point // nil when unknown
	Policy func(*scada.Point) Config
	Size   func(connection int) int // points of a connection
	// Gate reports whether the driver of the connection can throttle.
	Gate func(connection int) bool
}

// Controller decides the suppression of every point.
type Controller struct {
	site     Site
	open     map[int]*Suppression
	reported map[int]time.Time
	snooze   map[int]time.Time
}

// New creates a controller.
func New(site Site) *Controller {
	return &Controller{site: site, open: map[int]*Suppression{}, reported: map[int]time.Time{}, snooze: map[int]time.Time{}}
}

// NewController creates a controller for the points of a simulated site with
// one policy for all of them.
func NewController(cfg Config, points map[int]*scada.Point) *Controller {
	size := map[int]int{}
	for _, p := range points {
		size[p.Connection]++
	}
	return New(Site{
		Point:  func(id int) *scada.Point { return points[id] },
		Policy: func(*scada.Point) Config { return cfg },
		Size:   func(c int) int { return size[c] },
		Gate:   func(int) bool { return true },
	})
}

// Open returns the suppressions to apply, for the drivers.
func (c *Controller) Open() map[int]Suppression {
	out := make(map[int]Suppression, len(c.open))
	for id, s := range c.open {
		if !s.Observed {
			out[id] = *s
		}
	}
	return out
}

// Restore takes an entry found in the database: after a restart, or one a
// person made or changed. An entry already followed keeps its history.
func (c *Controller) Restore(now time.Time, s Suppression) {
	if old := c.open[s.Point]; old != nil && !old.Observed && !old.Manual && !s.Manual {
		old.Hold = s.Hold
		return
	}
	s.Observed = false
	s.raised, s.quiet, s.minute = now, now, now
	c.open[s.Point] = &s
}

// Forget drops an entry that is no longer in the database. Automation leaves
// the point alone for the time given: a person released it.
func (c *Controller) Forget(now time.Time, id int, leave time.Duration) {
	delete(c.open, id)
	if leave > 0 {
		c.snooze[id] = now.Add(leave)
	}
}

// Tick takes the detections of the last query and the changes received since
// the last tick, from the driver gates, or from hist for the drivers without
// one. A point without a number in traffic is not known to be quiet.
func (c *Controller) Tick(now time.Time, found []Detection, traffic map[int]int) []Action {
	var out []Action
	for _, d := range found {
		p := c.site.Point(d.Point)
		if p == nil || c.open[d.Point] != nil {
			continue
		}
		cfg := c.site.Policy(p)
		if cfg.Mode == Off || !cfg.exceeded(p, d) {
			continue
		}
		if t, ok := c.snooze[d.Point]; ok {
			if now.Before(t) {
				continue
			}
			delete(c.snooze, d.Point)
		}
		if yes, why := cfg.Protected(p); yes {
			out = c.report(out, now, d, "protected: "+why)
			continue
		}
		s := &Suppression{Point: d.Point, Level: Throttled, Interval: interval(p, cfg.Throttle), Since: now,
			Until: now.Add(cfg.Expiry), Observed: cfg.Mode == Observe, raised: now, quiet: now, minute: now}
		kind := ActionThrottle
		if !c.site.Gate(p.Connection) {
			// only the alarms can be stopped
			if !p.Digital || cfg.MaxLevel < Shelved {
				out = c.report(out, now, d, "the driver cannot throttle")
				continue
			}
			if !c.budget(cfg, p.Connection) {
				out = c.report(out, now, d, ReasonBudget)
				continue
			}
			kind, s.Level, s.Interval = ActionShelve, Shelved, interval(p, cfg.Shelve)
		}
		c.open[d.Point] = s
		out = append(out, Action{Kind: kind, Point: d.Point, Observed: s.Observed, Changes: d.Changes})
	}

	detected := map[int]Detection{}
	for _, d := range found {
		detected[d.Point] = d
	}
	ids := make([]int, 0, len(c.open))
	for id := range c.open {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		s := c.open[id]
		if s.Manual {
			continue
		}
		p := c.site.Point(id)
		if p == nil {
			continue
		}
		cfg := c.site.Policy(p)
		if s.Observed && cfg.Mode != Observe {
			delete(c.open, id) // detected again under the new policy
			continue
		}
		if !s.Observed && (cfg.Mode != Enforce || s.Level > cfg.MaxLevel) {
			delete(c.open, id)
			out = append(out, Action{Kind: ActionRelease, Point: id, From: s.Level, Reason: "policy changed"})
			continue
		}
		n, known := traffic[id]
		if s.Observed {
			n, known = detected[id].Changes, true
		}
		s.active += n
		s.count(now, p, cfg, n, known)
		if now.Sub(s.quiet) >= cfg.Quiet {
			delete(c.open, id)
			out = append(out, Action{Kind: ActionRelease, Point: id, Observed: s.Observed, From: s.Level, Reason: "quiet"})
			continue
		}
		s.Until = now.Add(cfg.Expiry)
		if s.Level == Throttled && p.Digital && !s.Hold && cfg.MaxLevel >= Shelved && now.Sub(s.raised) >= cfg.ShelveAfter {
			if s.active > cfg.Rule.Digital {
				if !c.budget(cfg, p.Connection) {
					out = c.report(out, now, Detection{Point: id, Changes: s.active}, ReasonBudget)
				} else {
					s.Level, s.Interval = Shelved, interval(p, cfg.Shelve)
					out = append(out, Action{Kind: ActionShelve, Point: id, Observed: s.Observed, From: Throttled, Changes: s.active})
				}
			}
			s.raised, s.active = now, 0
		}
	}
	return out
}

// count notes the traffic since the last tick, and moves the start of the
// quiet time when there was too much of it.
func (s *Suppression) count(now time.Time, p *scada.Point, cfg Config, n int, known bool) {
	switch {
	case !known:
		s.quiet, s.changes, s.minute = now, 0, now
	case p.Digital || s.Observed:
		if s.changes += n; s.changes > 1 {
			s.quiet, s.changes = now, 0
		}
	default:
		// an analog point always moves: compare its rate, minute by minute
		s.changes += n
		if s.changes > cfg.AnalogQuiet {
			s.quiet = now
		}
		if s.changes > cfg.AnalogQuiet || now.Sub(s.minute) >= time.Minute {
			s.changes, s.minute = 0, now
		}
	}
}

func (c *Controller) report(out []Action, now time.Time, d Detection, reason string) []Action {
	if t, ok := c.reported[d.Point]; ok && now.Sub(t) < reportEvery {
		return out
	}
	c.reported[d.Point] = now
	return append(out, Action{Kind: ActionReport, Point: d.Point, Reason: reason, Changes: d.Changes})
}

// interval keeps a point from becoming invalid by timeout while throttled.
func interval(p *scada.Point, d time.Duration) time.Duration {
	if p.InvalidAfter > 0 {
		d = min(d, time.Duration(p.InvalidAfter)*time.Second/3)
	}
	return d
}

func (c *Controller) budget(cfg Config, conn int) bool {
	n := 0
	for id, s := range c.open {
		if p := c.site.Point(id); s.Level == Shelved && !s.Manual && p != nil && p.Connection == conn {
			n++
		}
	}
	return n < max(cfg.BudgetPoints, int(cfg.BudgetShare*float64(c.site.Size(conn))))
}
