package clientapp

import (
	"context"
	"sync/atomic"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// A node that starts as standby polls with keepProtocolRunningWhileInactive,
// and publishes only once activated.
func TestStartsAsStandby(t *testing.T) {
	t.Parallel()
	plc := startPLC(t)
	for _, keep := range []bool{false, true} {
		db := newFakeDB(tagDoc(1, "DB1.DBW0", ""))
		var active atomic.Bool
		c := NewConnection(Normalize(bson.M{"ipAddresses": bson.A{plc.addr}, "pollingInterval": 50.0, "peerIdentification": false}), db)
		c.Cfg.KeepProtocolRunningWhileInactive = keep
		c.Active, c.LoadBindings = active.Load, db.bindings
		if err := c.Reload(context.Background()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Stop)
		startStandby([]*Connection{c})
		if !keep {
			if c.runCancel != nil {
				t.Error("started without the setting")
			}
			continue
		}
		eventually(t, "a read on standby", func() bool { st, _ := c.StatsDoc(); return st["reads"].(int64) > 2 })
		if db.value(1) != nil {
			t.Error("published on standby")
		}
		active.Store(true)
		c.Start()
		eventually(t, "the value after the activation", func() bool { return db.is(1, 0) })
	}
}
