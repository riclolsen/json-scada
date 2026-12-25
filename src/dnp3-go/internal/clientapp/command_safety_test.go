package clientapp

import (
	"context"
	"math"
	"testing"

	"github.com/dscsystems/go-dnp3/master"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// A value that is missing or not what the command takes must not be read as a
// number that operates the point.
func TestCommandValue(t *testing.T) {
	cases := []struct {
		name    string
		cmd     bson.M
		digital bool
		ok      bool
	}{
		{"missing", bson.M{}, true, false},
		{"null", bson.M{"value": nil}, false, false},
		{"text", bson.M{"value": "on"}, true, false},
		{"off", bson.M{"value": 0.0}, true, true},
		{"on", bson.M{"value": int32(1)}, true, true},
		{"boolean digital", bson.M{"value": true}, true, true},
		{"boolean setpoint", bson.M{"value": true}, false, false},
		{"digital -1", bson.M{"value": -1.0}, true, false},
		{"digital 2", bson.M{"value": 2.0}, true, false},
		{"digital NaN", bson.M{"value": math.NaN()}, true, false},
		{"setpoint", bson.M{"value": -12.5}, false, true},
		{"setpoint text number", bson.M{"value": "12.5"}, false, true},
		{"setpoint infinite", bson.M{"value": math.Inf(1)}, false, false},
	}
	for _, c := range cases {
		if _, ok := commandValue(c.cmd, c.digital); ok != c.ok {
			t.Errorf("%s: accepted=%v, want %v", c.name, ok, c.ok)
		}
	}
}

func TestExpiredDispatchResult(t *testing.T) {
	ok, description := describeResult(master.CommandResult{}, context.DeadlineExceeded)
	if ok || description != "FAILURE_COMMAND_EXPIRED" {
		t.Errorf("describeResult = %v %q", ok, description)
	}
}

// The invalidation keeps its place: values received before it are written
// before it, and later ones are not folded into an earlier entry.
func TestInvalidationKeepsItsPlaceInTheQueue(t *testing.T) {
	q := NewValueQueue()
	static := func(value float64) Dnp3Value { return Dnp3Value{ConnNumber: 1, Address: 5, Value: value} }
	q.Push(static(1))
	q.Push(Dnp3Value{ConnNumber: 1, Invalidate: true})
	q.Push(static(2))
	q.Push(static(3))
	batch, _ := q.Drain()
	check := func(batch []Dnp3Value) {
		t.Helper()
		if len(batch) != 3 || batch[0].Value != 1 || !batch[1].Invalidate || batch[2].Value != 3 {
			t.Fatalf("batch = %+v, want 1, invalidation, 3", batch)
		}
	}
	check(batch)

	// As after a failed write.
	q.Requeue(batch)
	q.Push(static(4))
	again, _ := q.Drain()
	if len(again) != 3 || again[2].Value != 4 {
		t.Fatalf("requeued = %+v, want the last static replaced by 4", again)
	}

	var sizes []int
	for rest := batch; len(rest) > 0; rest = rest[len(nextChunk(rest)):] {
		sizes = append(sizes, len(nextChunk(rest)))
	}
	if len(sizes) != 3 {
		t.Errorf("chunks = %v, want the invalidation alone between the values", sizes)
	}
}

// What a failed write did apply is not written again.
func TestDropApplied(t *testing.T) {
	q := NewValueQueue()
	for _, v := range []struct {
		address int
		value   float64
	}{{1, 1}, {1, 0}, {1, 1}, {2, 7}} {
		q.Push(Dnp3Value{ConnNumber: 1, Address: v.address, Value: v.value, IsEvent: true})
	}
	batch, _ := q.Drain()
	for i := range batch {
		batch[i].Retry = true
	}
	keys := repeatedRetries(batch)
	if len(keys) != 1 || keys[0].address != 1 {
		t.Fatalf("points to check = %+v, want address 1 only", keys)
	}
	// MongoDB holds the second value: the first two were applied.
	out := dropApplied(batch, map[valueKey]int64{keys[0]: batch[1].Seq})
	if len(out) != 2 || out[0].Value != 1 || out[0].Address != 1 || out[1].Address != 2 {
		t.Errorf("to write = %+v, want the third value of address 1 and address 2", out)
	}
	// Holding some other value, nothing was applied.
	if out := dropApplied(batch, map[valueKey]int64{keys[0]: 1}); len(out) != len(batch) {
		t.Errorf("to write = %d values, want all %d", len(out), len(batch))
	}
}
