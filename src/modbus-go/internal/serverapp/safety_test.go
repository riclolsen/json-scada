package serverapp

import (
	"context"
	"errors"
	"testing"

	"github.com/otfabric/go-modbus"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type failingSink struct{ n int }

func (s *failingSink) Insert(context.Context, bson.D) error {
	s.n++
	return errors.New("mongo down")
}

// The master learns that a command was not queued, the routing keeps the
// command's duration and select-before-operate, and a non-finite value is
// refused.
func TestCommandRelaySafety(t *testing.T) {
	cfg := Normalize(bson.M{"protocolConnectionNumber": 1.0})
	pm := NewPointMap(cfg)
	d, ok := ExtractTagDoc(bson.M{"_id": 10.0, "tag": "F", "type": "analog", "origin": "command",
		"protocolSourceConnectionNumber": 9.0, "protocolSourceCommandDuration": 2.0, "protocolSourceCommandUseSBO": true,
		"protocolDestinations": bson.A{bson.M{"protocolDestinationConnectionNumber": 1.0,
			"protocolDestinationCommonAddress": 1.0, "protocolDestinationObjectAddress": "hr:0",
			"protocolDestinationASDU": "float32"}}}, 1)
	if !ok {
		t.Fatal("no destination")
	}
	pm.Rebuild([]TagDoc{d})

	bad := &failingSink{}
	err := NewWriteHandler(cfg, bad, pm).MultiRegisterWrite(1, 0, []uint16{0x4020, 0}, "r")
	if !errors.Is(err, modbus.ErrServerDeviceFailure) || bad.n != 1 {
		t.Fatalf("failed insert: %v, %d insert(s)", err, bad.n)
	}

	sink := make(sinkCh, 1)
	wh := NewWriteHandler(cfg, sink, pm)
	if err := wh.MultiRegisterWrite(1, 0, []uint16{0x7fc0, 0}, "r"); !errors.Is(err, modbus.ErrIllegalDataValue) || len(sink) != 0 {
		t.Fatalf("NaN: %v", err)
	}
	if err := wh.MultiRegisterWrite(1, 0, []uint16{0x4020, 0}, "r"); err != nil || len(sink) != 1 {
		t.Fatalf("write: %v, queued %d", err, len(sink))
	}
	got := map[string]any{}
	for _, e := range <-sink {
		got[e.Key] = e.Value
	}
	if got["protocolSourceCommandDuration"] != 2.0 || got["protocolSourceCommandUseSBO"] != true {
		t.Fatalf("command doc %v", got)
	}
}
