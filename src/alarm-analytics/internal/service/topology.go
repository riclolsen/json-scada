/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package service

import (
	"context"
	"fmt"

	"alarm-analytics/internal/scada"
	"alarm-analytics/internal/store"
	"alarm-analytics/internal/topology"
)

// tagIDs gives the points small numbers, by tag. The alarms, the equipment
// models and the CIM bindings meet in them.
type tagIDs map[string]int

func (t tagIDs) id(tag string) int {
	i, ok := t[tag]
	if !ok {
		i = len(t) + 1
		t[tag] = i
	}
	return i
}

// siteTopology reads how the points are related: groups, equipment models and
// CIM networks. A source that fails keeps what it gave before.
type siteTopology struct {
	m   store.Mongo
	pg  *store.PG
	ids tagIDs

	models    *topology.Model
	modelText string // what models was built from
	cim       map[store.CIMModel]*topology.CIM
}

// refresh reads the sources again, and returns whether something changed. The
// networks are only read when their revision is new.
func (t *siteTopology) refresh(ctx context.Context) (bool, []error) {
	var errs []error
	changed := false
	w := topology.DefaultWeights()

	if specs, err := t.pg.EquipmentModels(ctx); err != nil {
		errs = append(errs, fmt.Errorf("equipment models: %w", err))
	} else if text := fmt.Sprint(specs); text != t.modelText || t.models == nil {
		t.models, t.modelText, changed = t.model(w.Model, specs), text, true
	}

	active, err := t.m.CIMModels(ctx)
	if err != nil {
		return changed, append(errs, fmt.Errorf("CIM models: %w", err))
	}
	keep := map[store.CIMModel]*topology.CIM{}
	for _, c := range active {
		if old, ok := t.cim[c]; ok {
			keep[c] = old
			continue
		}
		net, err := t.network(ctx, w.CIM, c)
		if err != nil {
			errs = append(errs, fmt.Errorf("CIM model %s: %w", c.ID, err))
			for k, old := range t.cim {
				if k.ID == c.ID {
					keep[k] = old
				}
			}
			continue
		}
		keep[c], changed = net, true
	}
	changed = changed || len(keep) != len(t.cim)
	t.cim = keep
	return changed, errs
}

// model relates the points of the instances. A parent is an asset of any
// model, or only a name that several assets share.
func (t *siteTopology) model(w topology.ModelWeights, specs []store.EquipmentModel) *topology.Model {
	m := &topology.Model{W: w, Asset: map[int]int{}}
	named := map[string]int{}
	asset := func(name string) int {
		i, ok := named[name]
		if !ok {
			i = len(m.Parent)
			named[name] = i
			m.Parent = append(m.Parent, -1)
		}
		return i
	}
	for _, s := range specs {
		for _, in := range s.Instances {
			a := asset(in.AssetID)
			if in.Parent != "" && in.Parent != in.AssetID {
				m.Parent[a] = asset(in.Parent)
			}
			for _, tag := range in.Bindings {
				m.Asset[t.ids.id(tag)] = a
			}
		}
	}
	return m
}

func (t *siteTopology) network(ctx context.Context, w topology.CIMWeights, c store.CIMModel) (*topology.CIM, error) {
	net, err := t.m.CIMNetwork(ctx, c)
	if err != nil {
		return nil, err
	}
	bindings, err := t.m.CIMBindings(ctx, c)
	if err != nil {
		return nil, err
	}
	spots := map[int]topology.Spot{}
	keys := make([]float64, 0, len(bindings))
	for _, b := range bindings {
		if s, ok := topology.BindingSpot(net, b.Element, b.Side); ok {
			spots[t.ids.id(b.Tag)] = s
			keys = append(keys, b.PointKey)
		}
	}
	bound, err := t.m.AlarmPoints(ctx, keys)
	if err != nil {
		return nil, err
	}
	points := make(map[int]*scada.Point, len(bound))
	for _, p := range bound {
		p.ID = t.ids.id(p.Tag)
		points[p.ID] = p
	}
	out := topology.NewCIM(w, net.Net, spots)
	out.Areas = topology.Areas(net.Net, spots, points)
	return out, nil
}

// topology combines the sources.
func (t *siteTopology) topology() topology.Topology {
	c := topology.Combined{}
	for _, n := range t.cim {
		c = append(c, n)
	}
	if t.models != nil && len(t.models.Asset) > 0 {
		c = append(c, t.models)
	}
	return append(c, topology.Groups{W: topology.DefaultWeights().Groups})
}

// placed is the number of points in the equipment models and in CIM.
func (t *siteTopology) placed() (models, cim int) {
	if t.models != nil {
		models = len(t.models.Asset)
	}
	for _, n := range t.cim {
		cim += len(n.Spots)
	}
	return models, cim
}
