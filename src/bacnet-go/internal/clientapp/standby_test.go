package clientapp

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// A node that starts as standby acquires with keepProtocolRunningWhileInactive,
// and publishes only once activated.
func TestStartsAsStandby(t *testing.T) {
	t.Parallel()
	dev := startDevice(t, 14, "127.0.0.1:0")
	const tag = "BMS;14;analog-input:1"
	for _, keep := range []bool{false, true} {
		// the tags are those the active node created
		db := newFakeDB()
		first, _ := startDriver(t, db, bson.M{"ipAddresses": bson.A{dev.addr}, "autoCreateTags": true})
		eventually(t, "the tags", func() bool { return db.value(tag)["valueAtSource"] == 21.1 })
		first.Stop()
		db.mu.Lock()
		clear(db.sets)
		db.mu.Unlock()

		c := NewConnection(Normalize(bson.M{"protocolConnectionNumber": 7.0, "ipAddressLocalBind": "127.0.0.1:0",
			"ipAddresses": bson.A{dev.addr}, "pollingInterval": 100.0}), db)
		c.Cfg.KeepProtocolRunningWhileInactive = keep
		c.Commands, c.Tags, c.LoadBindings = db, db, db.bindings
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
		eventually(t, "the session on standby", func() bool { _, on := c.StatsDoc(); return on })
		time.Sleep(300 * time.Millisecond)
		if v := db.value(tag)["valueAtSource"]; v != nil {
			t.Errorf("written on standby: %v", v)
		}
		c.Start()
		eventually(t, "the value after the activation", func() bool { return db.value(tag)["valueAtSource"] == 21.1 })
	}
}
