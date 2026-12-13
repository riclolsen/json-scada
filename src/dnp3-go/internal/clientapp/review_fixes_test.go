package clientapp

import (
	"errors"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestCommandAddressRejectsMalformed(t *testing.T) {
	cases := []struct {
		name string
		cmd  bson.M
		want int
		ok   bool
	}{
		{"missing", bson.M{}, -1, false},
		{"null", bson.M{"protocolSourceObjectAddress": nil}, -1, false},
		{"non-numeric", bson.M{"protocolSourceObjectAddress": "abc"}, -1, false},
		{"bool true", bson.M{"protocolSourceObjectAddress": true}, -1, false},
		{"bool false", bson.M{"protocolSourceObjectAddress": false}, -1, false},
		{"fractional", bson.M{"protocolSourceObjectAddress": 5.5}, -1, false},
		{"negative", bson.M{"protocolSourceObjectAddress": -1.0}, -1, false},
		{"too large", bson.M{"protocolSourceObjectAddress": 65541.0}, -1, false},
		{"zero", bson.M{"protocolSourceObjectAddress": 0.0}, 0, true},
		{"int32", bson.M{"protocolSourceObjectAddress": int32(7)}, 7, true},
		{"max", bson.M{"protocolSourceObjectAddress": 65535.0}, 65535, true},
	}
	for _, c := range cases {
		got, ok := commandAddress(c.cmd)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("%s: commandAddress = %d, %v; want %d, %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestResumeTokenLostOnlyForNonResumableErrors(t *testing.T) {
	if resumeTokenLost(errors.New("connection refused")) {
		t.Error("a network error must keep the resume token")
	}
	if resumeTokenLost(mongo.CommandError{Code: 91, Name: "ShutdownInProgress"}) {
		t.Error("a transient server error must keep the resume token")
	}
	if !resumeTokenLost(mongo.CommandError{Code: 286, Name: "ChangeStreamHistoryLost"}) {
		t.Error("ChangeStreamHistoryLost must drop the resume token")
	}
	if !resumeTokenLost(mongo.CommandError{Code: 280, Name: "ChangeStreamFatalError"}) {
		t.Error("ChangeStreamFatalError must drop the resume token")
	}
}

func TestCommandRunnerKeepsOrder(t *testing.T) {
	var (
		r    commandRunner
		mu   sync.Mutex
		got  []int
		done = make(chan struct{})
	)
	const n = 200
	for i := 0; i < n; i++ {
		r.run(func() {
			if i == 0 {
				// A slow first command must not let the later ones overtake it.
				time.Sleep(20 * time.Millisecond)
			}
			mu.Lock()
			got = append(got, i)
			if len(got) == n {
				close(done)
			}
			mu.Unlock()
		})
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("commands did not all run")
	}
	for i, v := range got {
		if v != i {
			t.Fatalf("command %d ran in position %d", v, i)
		}
	}
}

func TestQueueDiscard(t *testing.T) {
	q := NewValueQueue()
	q.Push(mkValue(30, 1, 1, false))
	q.Push(mkValue(30, 2, 2, true))
	if n := q.Discard(); n != 2 {
		t.Fatalf("Discard = %d, want 2", n)
	}
	if q.Len() != 0 {
		t.Fatalf("Len after Discard = %d", q.Len())
	}
	// The coalescing index must not point into the dropped values.
	q.Push(mkValue(30, 1, 3, false))
	if b, _ := q.Drain(); len(b) != 1 || b[0].Value != 3 {
		t.Fatalf("after Discard, Drain = %+v", b)
	}
}
