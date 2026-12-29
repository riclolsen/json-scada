/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package manager

import (
	"context"
	"errors"
	"sync"
	"time"

	"telegraf-go/internal/child"
	"telegraf-go/internal/mapping"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmodel"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

// The redundancy controller decides which node is active, but it signals an
// activation before its keep-alive is written, does not report a keep-alive
// that failed and stays active through database errors. The ownership adds what
// a writer needs: a generation that grows with every owner, confirmed against
// the instance document, and lost without a confirmation well before another
// node can take over (25 s).
const (
	confirmPeriod  = 3 * time.Second
	confirmTimeout = 4 * time.Second
	// confirmLimit is how long a generation is good without a confirmation.
	confirmLimit = 12 * time.Second
	// holdOff is how long a node waits after another process with its name
	// took the generation, so that the two do not take turns.
	holdOff = time.Minute
	// clockStep is the backward step of the clock that asks for a new
	// generation: values of the same one must have growing times.
	clockStep = 2 * time.Second
)

// ownership is the generation this process holds, if any.
type ownership struct {
	insts    *mongo.Collection
	node     string
	instance int

	// db serializes the database operations that read or change the
	// generation, so that a confirmation cannot meet a new one half way.
	db sync.Mutex

	mu         sync.Mutex // guards what follows
	generation uint64     // 0: none held
	epoch      uint64     // counts the times ownership was gained
	confirmed  time.Time
	expiry     *time.Timer
	ctx        context.Context // ends when the ownership does
	cancel     context.CancelCauseFunc
	blocked    time.Time // no acquisition before this
	changed    chan struct{}
}

func newOwnership(db *mongo.Database, node string, instance int) *ownership {
	return &ownership{
		insts: db.Collection(jsmongo.ProtocolDriverInstancesCollectionName,
			options.Collection().SetWriteConcern(writeconcern.Majority())),
		node: node, instance: instance, changed: make(chan struct{}, 1),
	}
}

// held is the generation, or 0 when none is held or its confirmation is too
// old. It reads no database.
func (o *ownership) held() uint64 {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.generation == 0 || time.Since(o.confirmed) >= confirmLimit {
		return 0
	}
	return o.generation
}

// period is the context and number of the present ownership; 0 without one.
func (o *ownership) period() (context.Context, uint64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.generation == 0 {
		return nil, 0
	}
	return o.ctx, o.epoch
}

func (o *ownership) wake() {
	select {
	case o.changed <- struct{}{}:
	default:
	}
}

// release gives the generation up. Everything that runs under it ends at once
// when cause is child.ErrForce.
func (o *ownership) release(cause error, reason string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.generation == 0 {
		return
	}
	if reason != "" {
		jslog.Log(jslog.LevelNoLog, "Ownership given up: %s", reason)
	}
	o.generation = 0
	o.expiry.Stop()
	o.cancel(cause)
	o.wake()
}

// filter matches the instance while this node may own it.
func (o *ownership) filter() bson.M {
	f := jsmodel.InstanceFilter(mapping.DriverName, o.instance)
	f["activeNodeName"] = o.node
	f["enabled"] = true
	return f
}

// acquire takes a new generation: greater than the stored one and at least the
// server time in milliseconds, so that it grows also after the instance is
// recreated or restored. Without one already held, it starts a period.
func (o *ownership) acquire(ctx context.Context) error {
	o.db.Lock()
	defer o.db.Unlock()
	o.mu.Lock()
	wait := time.Until(o.blocked)
	o.mu.Unlock()
	if wait > 0 {
		return nil
	}

	ctx, stop := context.WithTimeout(ctx, confirmTimeout)
	defer stop()
	start := time.Now()
	var doc bson.M
	err := o.insts.FindOneAndUpdate(ctx, o.filter(), mongo.Pipeline{{{Key: "$set", Value: bson.M{
		"ownershipGeneration": bson.M{"$max": bson.A{
			bson.M{"$add": bson.A{bson.M{"$ifNull": bson.A{"$ownershipGeneration", 0}}, 1}},
			bson.M{"$toDouble": "$$NOW"},
		}},
	}}}}, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&doc)
	if err != nil {
		return err
	}
	g := uint64(jsmongo.GetDouble(doc, "ownershipGeneration", 0))
	if g == 0 {
		return errors.New("no generation returned")
	}

	o.mu.Lock()
	defer o.mu.Unlock()
	if o.generation == 0 {
		o.epoch++
		o.ctx, o.cancel = context.WithCancelCause(context.Background())
		o.expiry = time.AfterFunc(confirmLimit, o.expire)
	}
	// the server answered after start, so this is on the safe side
	o.generation, o.confirmed = g, start
	o.expiry.Reset(confirmLimit - time.Since(start))
	jslog.Log(jslog.LevelNoLog, "Ownership generation %d", g)
	o.wake()
	return nil
}

func (o *ownership) expire() {
	o.mu.Lock()
	old := o.generation != 0 && time.Since(o.confirmed) >= confirmLimit
	o.mu.Unlock()
	if old {
		o.release(child.ErrForce, "not confirmed by the database for "+confirmLimit.String())
	}
}

// confirm checks that the instance is enabled, this node active and the
// generation unchanged. A failure of the database is left to the expiry.
func (o *ownership) confirm(ctx context.Context) {
	o.db.Lock()
	defer o.db.Unlock()
	o.mu.Lock()
	g := o.generation
	o.mu.Unlock()
	if g == 0 {
		return
	}
	ctx, stop := context.WithTimeout(ctx, confirmTimeout)
	defer stop()
	start := time.Now()
	f := o.filter()
	f["ownershipGeneration"] = float64(g)
	res, err := o.insts.UpdateOne(ctx, f, bson.M{"$currentDate": bson.M{"ownershipConfirmedTimeTag": true}})
	switch {
	case err != nil:
		jslog.Log(jslog.LevelDetailed, "Ownership not confirmed: %v", err)
	case res.MatchedCount == 1:
		o.mu.Lock()
		defer o.mu.Unlock()
		if o.generation == g {
			o.confirmed = start
			o.expiry.Reset(confirmLimit - time.Since(start))
		}
	default:
		// still the active node by name: another process uses it
		n, err := o.insts.CountDocuments(ctx, o.filter())
		if err == nil && n == 1 {
			o.mu.Lock()
			o.blocked = time.Now().Add(holdOff)
			o.mu.Unlock()
			o.release(child.ErrForce, "another process took the generation; is the node name "+o.node+" used twice?")
			return
		}
		o.release(child.ErrForce, "the instance is disabled, gone or owned by another node")
	}
}

// watch confirms the generation until ctx ends.
func (o *ownership) watch(ctx context.Context) {
	t := time.NewTicker(confirmPeriod)
	defer t.Stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		now := time.Now()
		if steppedBack(last, now) && o.held() != 0 {
			jslog.Log(jslog.LevelNoLog, "The clock went back")
			if err := o.acquire(ctx); err != nil {
				o.release(child.ErrForce, "no new generation after the clock went back")
			}
		}
		last = now
		o.confirm(ctx)
	}
}

// steppedBack compares the wall clock with the monotonic clock between two
// readings.
func steppedBack(last, now time.Time) bool {
	return now.Sub(last)-now.Round(0).Sub(last.Round(0)) > clockStep
}
