/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

import (
	"context"
	"errors"
	"testing"

	"github.com/otfabric/go-ads/adscodec"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// A STOP that arrives while the values are read leaves them all not current.
func TestStopDuringRead(t *testing.T) {
	ctx := context.Background()
	plc := newPLC(t, 851, routed())
	add(t, plc, "Main.a", "INT", le16(11)...)
	db := newFakeDB(tagDoc(1, "Main.a", ""), tagDoc(2, "%MW0", "INT"))
	c := newDriver(t, db, bson.M{"ipAddresses": bson.A{serve(t, plc)}})
	c.pub.enable(true)
	s := &session{c: c, e: c.Cfg.Endpoints[0]}
	if err := s.dial(ctx); err != nil {
		t.Fatal(err)
	}
	defer s.close()
	r := s.newRuntime(851)
	if err := r.cycle(ctx, true); err != nil {
		t.Fatal(err)
	}
	for _, only := range []bool{false, true} { // of both kinds, of the direct ones
		items := r.order
		if only {
			items = nil
			for _, it := range r.order {
				if it.addr.Direct() {
					items = append(items, it)
				}
			}
		}
		r.setState(adscodec.StateRun)
		r.post(event{state: adscodec.StateStop})
		if _, err := r.read(ctx, items, true); err != nil {
			t.Fatal(err)
		}
		for k, l := range c.pub.last {
			if !l.v.Invalid || !l.v.NotTopical {
				t.Errorf("%s is current in Stop: %+v", k, l.v)
			}
		}
	}
}

// demoting suspends the connection with the first tag it inserts.
type demoting struct {
	*fakeTags
	c *Connection
}

func (d demoting) Insert(ctx context.Context, doc bson.M) error {
	err := d.fakeTags.Insert(ctx, doc)
	d.c.Suspend()
	return err
}

func TestAutoTagsStopOnDemotion(t *testing.T) {
	ctx := context.Background()
	c := NewConnection(Config{KeepProtocolRunningWhileInactive: true}, newFakeDB())
	store := &fakeTags{db: newFakeDB()}
	c.Tags = demoting{store, c}
	found := []variable{{name: "MAIN.a", typ: "INT"}, {name: "MAIN.b", typ: "INT"}}
	n, err := c.storeTags(ctx, c.owner.Term(), 851, found)
	if n != 1 || !errors.Is(err, errDemoted) && !errors.Is(err, context.Canceled) {
		t.Fatal(n, err)
	}
	// active again: what is left is made
	c.Tags = store
	if n, err = c.storeTags(ctx, c.owner.Term(), 851, found); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	c.Active = func() bool { return false }
	if n, err = c.storeTags(ctx, c.owner.Term(), 852, found); n != 0 || !errors.Is(err, errDemoted) {
		t.Fatal(n, err)
	}
}

func TestAutoTagAliases(t *testing.T) {
	types, err := adscodec.NewTypes([]adscodec.DataType{
		{Name: "T_Flag", Type: "BOOL", Size: 1, DataType: 33, Flags: adscodec.TypeFlagDataType},
		{Name: "T_Buffer", Type: "INT", Size: 202, DataType: 2, Flags: adscodec.TypeFlagDataType,
			Dimensions: []adscodec.Dimension{{Length: 101}}},
	}, adscodec.TypeLimits{})
	if err != nil {
		t.Fatal(err)
	}
	collect := func(s adscodec.Symbol, topics ...string) (out []variable) {
		expand(types, s, newTopicFilter(topics), 0, func(v variable) bool { out = append(out, v); return true })
		return out
	}
	flag := collect(adscodec.Symbol{Name: "MAIN.flag", Type: "T_Flag", Size: 1, DataType: 33})
	if len(flag) != 1 || flag[0].typ != "T_Flag" {
		t.Fatal(flag)
	}
	if typ := new(Connection).tagDoc(851, flag[0], "f", 1, false)["type"]; typ != "digital" {
		t.Error("alias of BOOL is", typ)
	}
	buf := adscodec.Symbol{Name: "MAIN.buf", Type: "T_Buffer", Size: 202, DataType: 2}
	if n := len(collect(buf)); n != 0 {
		t.Error("a large array without a filter:", n)
	}
	if n := len(collect(buf, "MAIN.buf")); n != 101 {
		t.Error("a large array that is named:", n)
	}
}
