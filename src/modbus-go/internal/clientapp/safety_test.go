package clientapp

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"modbus-go/internal/mbcore"

	"github.com/otfabric/go-modbus"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type ackStore struct{ acks chan string }

func (ackStore) Watch(context.Context, float64, func(bson.M)) {}
func (s ackStore) Ack(_ context.Context, _ any, _ bool, desc string) error {
	s.acks <- desc
	return nil
}

func (s *countSink) writes() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.ops)
}

// An unusable unit id or value never reaches the wire: no broadcast, no zero,
// no wrapped or saturated number.
func TestCommandRefusals(t *testing.T) {
	c := NewConnection(Normalize(bson.M{}), &countSink{})
	for _, tc := range []struct {
		addr, asdu string
		unit       any
		value      any
		want       string
	}{
		{"co:1", "", nil, 1.0, "invalid unit id"},
		{"co:1", "", "", 1.0, "invalid unit id"},
		{"co:1", "", "bad", 1.0, "invalid unit id"},
		{"co:1", "", 0.4, 1.0, "invalid unit id"},
		{"co:1", "", 256.0, 1.0, "invalid unit id"},
		{"co:1", "", false, 1.0, "invalid unit id"},
		{"co:1", "", 1.0, nil, "invalid value for an ON/OFF command"},
		{"hr:1", "uint16", 1.0, nil, "invalid value for a numeric command"},
		{"hr:1", "float32", 1.0, "NaN", "invalid value for a numeric command"},
		{"hr:1", "uint16", 1.0, 70000.0, "value 70000 out of range"},
		{"hr:1", "bcd16", 1.0, -1.0, "value -1 out of range"},
		{"hr:1", "bcd16", 1.0, 10000.0, "value 10000 out of range"},
		{"hr:1", "uint64", 1.0, -1.0, "value -1 out of range"},
		{"hr:1", "int64", 1.0, 1e19, "value 10000000000000000000 out of range"},
		{"hr:1", "float32", 1.0, 1e39, "value 1e+39 out of range"},
		{"hr:1", "string:4", 1.0, 1.0, "a string point needs valueString"},
	} {
		ok, desc := c.executeCommand(context.Background(), nil, bson.M{
			"protocolSourceObjectAddress": tc.addr, "protocolSourceASDU": tc.asdu,
			"protocolSourceCommonAddress": tc.unit, "value": tc.value,
		}, nil)
		if ok || !strings.HasPrefix(desc, tc.want) {
			t.Errorf("%s %s unit=%v value=%v: got %v %q, want %q", tc.addr, tc.asdu, tc.unit, tc.value, ok, desc, tc.want)
		}
	}
}

func TestWritesAreNotRetried(t *testing.T) {
	c := NewConnection(Normalize(bson.M{"maxRetries": 2.0}), &countSink{})
	for fc, want := range map[byte]int{
		mbcore.FCReadHoldingRegisters: 3, mbcore.FCWriteSingleCoil: 1, mbcore.FCWriteSingleRegister: 1,
		mbcore.FCWriteMultipleRegisters: 1, mbcore.FCMaskWriteRegister: 1,
	} {
		n := 0
		_ = c.exec(context.Background(), true, 1, []byte{fc, 0, 0, 0, 1, 0, 0}, func(context.Context) error {
			n++
			return modbus.ErrRequestTimedOut
		})
		if n != want {
			t.Errorf("FC%d: %d attempts, want %d", fc, n, want)
		}
	}
}

// A command waiting for the link is dropped when the node loses ownership,
// even if it is active again by then, or when it expires.
func TestCommandCheckedAtDispatch(t *testing.T) {
	for name, tc := range map[string]struct {
		age   time.Duration
		while func(c *Connection)
		want  string
	}{
		"failover and back": {0, func(c *Connection) { c.Revoke() }, "this node is no longer the active one"},
		"expiry":            {9900 * time.Millisecond, func(*Connection) { time.Sleep(200 * time.Millisecond) }, "command expired"},
	} {
		c := NewConnection(Normalize(bson.M{}), &countSink{})
		acks := ackStore{make(chan string, 1)}
		c.Commands = acks
		c.client = new(modbus.Client) // never used: the command stops in the gate
		c.connected.Store(true)
		c.gate.acquire(true)
		go c.HandleCommand(context.Background(), bson.M{
			"protocolSourceObjectAddress": "co:1", "protocolSourceCommonAddress": 1.0,
			"value": 1.0, "timeTag": time.Now().Add(-tc.age),
		})
		time.Sleep(50 * time.Millisecond)
		tc.while(c)
		c.gate.release()
		if got := <-acks.acks; got != tc.want {
			t.Errorf("%s: ack %q, want %q", name, got, tc.want)
		}
	}
	c := NewConnection(Normalize(bson.M{}), &countSink{})
	acks := ackStore{make(chan string, 1)}
	c.Commands = acks
	c.HandleCommand(context.Background(), bson.M{"protocolSourceObjectAddress": "co:1", "value": 1.0})
	if got := <-acks.acks; got != "command without a valid timeTag" {
		t.Errorf("ack %q", got)
	}
}

func TestStandbyDoesNotInvalidate(t *testing.T) {
	sink := &countSink{}
	c := NewConnection(Normalize(bson.M{}), sink)
	var active atomic.Bool
	c.Active = active.Load
	c.SetBindings([]bson.M{{"_id": "a", "tag": "A", "protocolSourceObjectAddress": "hr:0"}})
	if c.publishAllInvalid(context.Background()) || sink.writes() != 0 {
		t.Fatal("standby wrote, or took the invalidation as done")
	}
	active.Store(true)
	if !c.publishAllInvalid(context.Background()) || sink.writes() != 1 {
		t.Fatal("active node did not invalidate")
	}
}

// The bit written is the bit a read with the same byte order tests.
func TestWireBitMatchesRead(t *testing.T) {
	for _, order := range []string{"uint16_AB", "uint16_BA"} {
		asdu, err := mbcore.ParseAsdu(order, mbcore.AreaHolding, Normalize(bson.M{}).Defaults())
		if err != nil {
			t.Fatal(err)
		}
		for bit := range 16 {
			w := uint16(1) << wireBit(bit, asdu.Perm)
			if got := registerWord([]byte{byte(w >> 8), byte(w)}, 0, asdu.Perm); got != 1<<bit {
				t.Fatalf("%s bit %d reads as %#x", order, bit, got)
			}
		}
	}
}

func TestResumeTokenLost(t *testing.T) {
	if resumeTokenLost(errors.New("connection refused")) || resumeTokenLost(mongo.CommandError{Code: 91}) {
		t.Fatal("a transient error drops the token")
	}
	if !resumeTokenLost(mongo.CommandError{Code: 286}) || !resumeTokenLost(mongo.CommandError{Code: 280}) {
		t.Fatal("a lost history keeps the token")
	}
}
