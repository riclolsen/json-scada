/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package service

import (
	"context"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jsconfig"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmodel"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsredundancy"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"alarm-analytics/internal/store"
)

// Identity of the service in protocolDriverInstances.
const (
	DriverName = "ALARM-ANALYTICS"
	Version    = "0.4.1"
)

// Service is one instance.
type Service struct {
	Config   jsconfig.Config
	Instance int

	redundancy jsredundancy.Controller
	enabled    atomic.Bool
	mu         sync.Mutex
	status     Status
	incidents  IncidentStatus
	health     HealthStatus
}

// Run works until the context ends or the instance is disabled.
func (s *Service) Run(ctx context.Context) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	cli, db, err := jsmongo.ConnectAndWait(ctx, s.Config)
	if err != nil {
		return nil // the context ended
	}
	defer func() { _ = cli.Disconnect(context.Background()) }()
	m := store.Mongo{DB: db}
	if err := s.ensureInstance(ctx, db); err != nil {
		return err
	}
	if err := m.EnsureIndexes(ctx); err != nil {
		jslog.Log(jslog.LevelBasic, "Error creating the indexes: %v", err)
	}
	if err := m.EnsureIncidentIndexes(ctx); err != nil {
		jslog.Log(jslog.LevelBasic, "Error creating the indexes: %v", err)
	}
	if err := m.EnsureFindingIndexes(ctx); err != nil {
		jslog.Log(jslog.LevelBasic, "Error creating the indexes: %v", err)
	}
	if err := m.CreateSystemPoint(ctx, budgetKey, BudgetTag, "Too Many Chattering Points", "TOO MANY", "NORMAL"); err != nil {
		jslog.Log(jslog.LevelBasic, "Error creating the system point: %v", err)
	}
	pg, err := store.OpenPG(ctx, s.Config.PostgresqlConnectionString)
	if err != nil {
		return err
	}
	defer pg.Close()

	s.enabled.Store(true)
	s.redundancy = jsredundancy.Controller{Config: s.Config, DriverName: DriverName, InstanceNumber: s.Instance,
		OnInstance: func(_ *mongo.Database, inst bson.M, _ bool) {
			if !jsmodel.InstanceFromDoc(inst).Enabled {
				jslog.Log(jslog.LevelNoLog, "The instance is disabled. Exiting.")
				stop()
			}
		},
		OnTick: s.writeStats,
	}
	go s.redundancy.Run(ctx)

	var wg sync.WaitGroup
	// on its own: the incidents do not wait for the historian
	wg.Go(func() {
		var in *Incidents
		s.loop(ctx, "Incidents", PollPeriod, func() { in = nil }, func(ctx context.Context, now time.Time) error {
			if in == nil {
				in = NewIncidents(m, pg)
			}
			err := in.Tick(ctx, now)
			in.Status.Error = errorText(err)
			s.mu.Lock()
			s.incidents = in.Status
			s.mu.Unlock()
			return err
		})
	})
	wg.Go(func() {
		var h *Health
		s.loop(ctx, "Sensor health", HealthPeriod, func() { h = nil }, func(ctx context.Context, now time.Time) error {
			if h == nil {
				h = NewHealth(m, pg)
			}
			err := h.Tick(ctx, now)
			h.Status.Error = errorText(err)
			s.mu.Lock()
			s.health = h.Status
			s.mu.Unlock()
			return err
		})
	})
	var c *Chatter
	s.loop(ctx, "Chatter control", TickPeriod, func() { c = nil }, func(ctx context.Context, now time.Time) error {
		if c == nil {
			c = NewChatter(m, pg)
		}
		err := c.Tick(ctx, now)
		c.Status.Error = errorText(err)
		s.mu.Lock()
		s.status = c.Status
		s.mu.Unlock()
		return err
	})
	wg.Wait()
	return nil
}

// loop calls work in a period while this node is the active one, and logs
// each error once. reset drops the memory: work starts again from the
// database.
func (s *Service) loop(ctx context.Context, name string, period time.Duration, reset func(), work func(context.Context, time.Time) error) {
	last := ""
	t := time.NewTicker(period)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			if !s.redundancy.Active() {
				reset()
				continue
			}
			tctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			text := errorText(work(tctx, now))
			cancel()
			if text != last && ctx.Err() == nil {
				if text == "" {
					jslog.Log(jslog.LevelBasic, "%s: working normally again", name)
				} else {
					jslog.Log(jslog.LevelBasic, "%s: %s", name, text)
				}
				last = text
			}
		}
	}
}

// writeStats publishes the state of the service with its keep-alive.
func (s *Service) writeStats(db *mongo.Database) {
	s.mu.Lock()
	st, in, he := s.status, s.incidents, s.health
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := db.Collection(jsmongo.ProtocolDriverInstancesCollectionName).UpdateOne(ctx,
		jsmodel.InstanceFilter(DriverName, s.Instance), bson.M{"$set": bson.M{
			"softwareVersion": Version,
			"stats": bson.M{"nodeName": s.Config.NodeName, "timeTag": time.Now(),
				"historianLagSeconds": math.Round(st.Lag.Seconds()), "throttled": float64(st.Throttled),
				"shelved": float64(st.Shelved), "scanOff": float64(st.ScanOff), "manual": float64(st.Manual), "needsReview": float64(st.NeedsReview),
				"error": st.Error, "incidents": float64(in.Active), "incidentsBehindSeconds": math.Round(in.Behind.Seconds()),
				"incidentsError": in.Error, "topologyError": in.TopologyText,
				"pointsInModels": float64(in.Models), "pointsInCIM": float64(in.CIM),
				"healthError": he.Error, "healthHour": he.Hour, "healthPoints": float64(he.Points),
				"findings": float64(he.Findings), "findingsHidden": float64(he.Hidden),
				"referenceError": he.Reference}}})
	if err != nil {
		jslog.Log(jslog.LevelDetailed, "Error writing the statistics: %v", err)
	}
}

// ensureInstance creates the instance document when it does not exist.
func (s *Service) ensureInstance(ctx context.Context, db *mongo.Database) error {
	coll := db.Collection(jsmongo.ProtocolDriverInstancesCollectionName)
	fctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	n, err := coll.CountDocuments(fctx, jsmodel.InstanceFilter(DriverName, s.Instance))
	if err != nil || n > 0 {
		return err
	}
	jslog.Log(jslog.LevelNoLog, "Instance config not found, creating one...")
	_, err = coll.InsertOne(fctx, bson.M{
		"protocolDriver": DriverName, "protocolDriverInstanceNumber": float64(s.Instance), "enabled": true,
		"logLevel": 1.0, "nodeNames": bson.A{}, "activeNodeName": s.Config.NodeName,
		"activeNodeKeepAliveTimeTag": jsmongo.Now(), "keepProtocolRunningWhileInactive": false,
	})
	return err
}
