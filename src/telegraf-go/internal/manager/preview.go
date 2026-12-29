/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package manager

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"sync"
	"time"

	"telegraf-go/internal/child"
	"telegraf-go/internal/config"
	"telegraf-go/internal/gateway"
	"telegraf-go/internal/mapping"
	"telegraf-go/internal/plugins"
	"telegraf-go/internal/preview"
	"telegraf-go/internal/render"
	"telegraf-go/internal/store"
	"telegraf-go/internal/tagfeed"

	"github.com/riclolsen/json-scada/src/go-common/jslog"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// PreviewCollection holds the preview jobs the server creates. The driver
// claims those of its instance and writes their results, and nothing else.
const PreviewCollection = "telegrafPreviews"

const (
	previewPeriod = 2 * time.Second
	// managedBudget bounds a one-shot collection, externalWait the wait for
	// the next batch of an agent.
	managedBudget = 15 * time.Second
	// pushWait is how many seconds an input that is sent its data waits for it.
	pushWait     = "8"
	externalWait = 60 * time.Second
	// resultLife is how long a finished job stays.
	resultLife = 2 * time.Minute
	maxMetrics = 2000
)

// capture takes a copy of one accepted batch of a connection.
type capture struct {
	connection int
	batch      chan []mapping.Metric
}

func (c *capture) offer(connection int, batch []mapping.Metric) {
	if c != nil && c.connection == connection {
		select {
		case c.batch <- batch:
		default:
		}
	}
}

type job struct {
	ID         any    `bson:"_id"`
	Connection bson.M `bson:"connection"`
}

// previews runs the jobs of the instance, one at a time, while this node owns
// it.
func (m *Manager) previews(ctx context.Context, db *mongo.Database) {
	coll := db.Collection(PreviewCollection)
	tick := time.NewTicker(previewPeriod)
	defer tick.Stop()
	var swept uint64
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		owned, epoch := m.own.period()
		g := m.own.held()
		if g == 0 || !m.ready() {
			continue
		}
		mine := bson.M{"protocolDriverInstanceNumber": m.instance}
		if epoch != swept {
			// jobs of a former owner end as failures: the engineer asks again
			_, err := coll.UpdateMany(ctx,
				bson.M{"protocolDriverInstanceNumber": m.instance, "status": "running", "generation": bson.M{"$lt": float64(g)}},
				bson.M{"$set": bson.M{"status": "failed", "error": "the node that ran the preview stopped being active"}})
			if err == nil {
				swept = epoch
			}
		}
		mine["status"], mine["expiresAt"] = "pending", bson.M{"$gt": time.Now()}
		var j job
		err := coll.FindOneAndUpdate(ctx, mine,
			bson.M{"$set": bson.M{"status": "running", "claimedBy": m.cfg.NodeName, "generation": float64(g),
				"expiresAt": time.Now().Add(externalWait + resultLife)}},
			options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&j)
		if err != nil {
			if !errors.Is(err, mongo.ErrNoDocuments) && ctx.Err() == nil {
				jslog.Log(jslog.LevelDetailed, "Preview jobs not read: %v", err)
			}
			continue
		}
		m.preview(owned, db, j, g)
	}
}

// preview runs a claimed job and stores its outcome.
func (m *Manager) preview(owned context.Context, db *mongo.Database, j job, generation uint64) {
	coll := db.Collection(PreviewCollection)
	ctx, cancel := context.WithCancel(owned)
	defer cancel()
	running := bson.M{"_id": j.ID, "status": "running", "generation": float64(generation)}
	var watched sync.WaitGroup
	watched.Go(func() { // the engineer may cancel
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			if err := coll.FindOne(ctx, running).Err(); errors.Is(err, mongo.ErrNoDocuments) {
				cancel()
			}
		}
	})

	res, err := m.sample(ctx, db, j.Connection)
	cancel()
	watched.Wait()

	set := bson.M{"status": "done", "error": "", "expiresAt": time.Now().Add(resultLife)}
	switch {
	case owned.Err() != nil:
		set["status"], set["error"] = "failed", "the node that ran the preview stopped being active"
	case err != nil:
		set["status"], set["error"] = "failed", err.Error()
		jslog.Log(jslog.LevelBasic, "Preview failed: %v", err)
	}
	if set["status"] == "done" {
		set["result"] = res
	}
	wctx, done := context.WithTimeout(context.WithoutCancel(owned), 5*time.Second)
	defer done()
	if _, err := coll.UpdateOne(wctx, running, bson.M{"$set": set}); err != nil {
		jslog.Log(jslog.LevelNoLog, "Preview result not written: %v", err)
	}
}

// sample collects from the connection of a draft and maps what comes.
func (m *Manager) sample(ctx context.Context, db *mongo.Database, doc bson.M) (preview.Result, error) {
	var none preview.Result
	c, err := config.ParseConnection(doc)
	if err != nil {
		return none, err
	}
	if c.Options.Mode == config.Output {
		return m.sampleTags(ctx, db, c)
	}
	var metrics []mapping.Metric
	var lines []string
	if c.Options.Mode == config.Managed {
		metrics, lines, err = m.collectOnce(ctx, c)
	} else {
		metrics, err = m.awaitBatch(ctx, c.Number)
	}
	if err != nil {
		return none, err
	}
	res, err := preview.Build(ctx, store.New(db, c), c, metrics, time.Now())
	if err != nil {
		return none, err
	}
	if lines != nil {
		res.Errors = lines
	}
	if len(metrics) == 0 && len(lines) == 0 {
		res.Errors = []string{"the input gave no data"}
	}
	return res, nil
}

// collectOnce runs telegraf for a single collection of a managed draft, into
// a listener of its own that stores nothing.
func (m *Manager) collectOnce(ctx context.Context, c config.Connection) ([]mapping.Metric, []string, error) {
	if err := m.locate(); err != nil {
		return nil, nil, err
	}
	var mu sync.Mutex
	var metrics []mapping.Metric
	g := gateway.New(false, func() bool { return true })
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, nil, err
	}
	s := g.Server()
	serve(s, l)
	defer shutdown(s)
	token := rand.Text()
	g.SetRoutes([]gateway.Route{{Connection: c, Token: token,
		Ingest: func(_ context.Context, _ string, batch []mapping.Metric) error {
			mu.Lock()
			defer mu.Unlock()
			metrics = append(metrics, batch[:min(len(batch), maxMetrics-len(metrics))]...)
			return nil
		}}})

	file, sec, err := m.one(ctx, c, l.Addr().String(), m.secretsFile(false))
	if err != nil {
		return nil, nil, err
	}
	p := plan{secrets: map[int]secret{c.Number: sec}}
	env, redact := p.env([]config.Connection{c})
	env = append(env, render.TokenEnv(c.Number)+"="+token)
	ctx, cancel := context.WithTimeout(ctx, managedBudget)
	defer cancel()
	redact = append(redact, token)
	lines, err := child.Once(ctx, m.binary, m.stateDir, file, env, redact)
	if err != nil {
		return nil, nil, err
	}
	taken := func() []mapping.Metric {
		mu.Lock()
		defer mu.Unlock()
		return metrics
	}
	if len(taken()) > 0 || len(lines) > 0 || !c.Options.Own() {
		return taken(), lines, nil
	}
	if d, err := m.describe(ctx, plugins.Inputs, c.Options.Input.Plugin); err == nil && d.Service {
		// a plugin that waits for data gets some time to receive it; telegraf
		// counts among these some that ask for it, which had their turn
		lines, err = child.Once(ctx, m.binary, m.stateDir, file, env, redact, "--test-wait", pushWait)
		if err != nil {
			return nil, nil, err
		}
	}
	return taken(), lines, nil
}

// sampleTags shows the values an output connection would send. Telegraf only
// checks the configuration: nothing is sent.
func (m *Manager) sampleTags(ctx context.Context, db *mongo.Database, c config.Connection) (preview.Result, error) {
	var none preview.Result
	if err := m.locate(); err != nil {
		return none, err
	}
	file, sec, err := m.one(ctx, c, "127.0.0.1:1", m.secretsFile(false))
	if err != nil {
		return none, err
	}
	if err := m.check(ctx, plan{file: file, secrets: map[int]secret{c.Number: sec}}, []config.Connection{c}); err != nil {
		return none, err
	}
	values, err := tagfeed.New(db, *c.Options.Source).Snapshot(ctx)
	if err != nil {
		return none, err
	}
	return preview.Tags(values), nil
}

// awaitBatch waits for the next batch the route of an external connection
// accepts. Its handling does not change.
func (m *Manager) awaitBatch(ctx context.Context, number int) ([]mapping.Metric, error) {
	c := m.running.Load().conns[number]
	if c == nil || c.cfg.Options.Mode != config.External || !c.cfg.Open() {
		return nil, errors.New("the connection has no open route on the driver: save it enabled, with a user name and password, and apply")
	}
	want := &capture{connection: number, batch: make(chan []mapping.Metric, 1)}
	m.capture.Store(want)
	defer m.capture.Store(nil)
	select {
	case batch := <-want.batch:
		return batch, nil
	case <-time.After(externalWait):
		return nil, errors.New("no batch was accepted in time: see the statistics of the connection and the log of the agent")
	case <-ctx.Done():
		return nil, errors.New("cancelled")
	}
}
