package manager

import (
	"testing"
	"time"

	"telegraf-go/internal/config"
	"telegraf-go/internal/store"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func managedDoc(number int) bson.M {
	return bson.M{"protocolConnectionNumber": float64(number), "enabled": true, "name": "M",
		"options": `{"version":1,"mode":"managed","input":{"plugin":"mem","intervalMs":10000},"mapping":{"namespace":"N"},"limits":{}}`}
}

func externalDoc(number int) bson.M {
	return bson.M{"protocolConnectionNumber": float64(number), "enabled": true, "name": "E",
		"username": "u", "password": "p", "ipAddressLocalBind": "127.0.0.1:1234",
		"options": `{"version":1,"mode":"external","mapping":{"namespace":"N","rules":[{"measurement":"mem","fields":{"f":{}}}]},"limits":{}}`}
}

func with(d bson.M, key string, value any) bson.M {
	out := bson.M{}
	for k, v := range d {
		out[k] = v
	}
	out[key] = value
	return out
}

func newStore(config.Connection) *store.Store { return new(store.Store) }

func TestBuildKeepsWhatDidNotChange(t *testing.T) {
	docs := []bson.M{managedDoc(1), externalDoc(2)}
	first := build(docs, nil, false, newStore)
	same := build(docs, first, false, newStore)
	for n, c := range first.conns {
		if same.conns[n].store != c.store || same.conns[n].tally != c.tally {
			t.Errorf("connection %d was not kept", n)
		}
	}
	renamed := build([]bson.M{with(managedDoc(1), "name", "other"), externalDoc(2)}, first, false, newStore)
	if renamed.conns[1].store == first.conns[1].store || renamed.conns[1].tally != first.conns[1].tally {
		t.Error("a changed connection needs a new store and the same tally")
	}
	if renamed.conns[2].store != first.conns[2].store {
		t.Error("the unchanged connection lost its store")
	}
	if fresh := build(docs, first, true, newStore); fresh.conns[1].store == first.conns[1].store {
		t.Error("a new ownership needs new stores")
	}
}

func TestBuildReportsInvalid(t *testing.T) {
	s := build([]bson.M{managedDoc(1), with(managedDoc(2), "options", "{}"),
		with(managedDoc(3), "enabled", false)}, nil, false, newStore)
	if len(s.conns) != 1 || len(s.invalid) != 1 || s.invalid[2] == "" {
		t.Errorf("conns %v invalid %v", s.conns, s.invalid)
	}
}

func TestRevoke(t *testing.T) {
	docs := []bson.M{managedDoc(1), externalDoc(2)}
	s := build(docs, nil, false, newStore)
	s.revision = 7
	// pending edits are not revocations
	if revoke(s, []bson.M{with(managedDoc(1), "name", "x"), with(externalDoc(2), "ipAddresses", bson.A{"10.0.0.1"})}) != nil {
		t.Error("a pending edit was applied")
	}
	for name, gone := range map[string][]bson.M{
		"disabled":         {with(managedDoc(1), "enabled", false), externalDoc(2)},
		"deleted or moved": {externalDoc(2)},
	} {
		next := revoke(s, gone)
		if next == nil || next.conns[1] != nil || next.conns[2] == nil || next.revision != 7 {
			t.Errorf("%s: %+v", name, next)
		}
	}
	next := revoke(s, []bson.M{managedDoc(1), with(externalDoc(2), "password", "new")})
	if next == nil || next.conns[2].cfg.Open() || next.conns[2].store != s.conns[2].store {
		t.Fatalf("changed password: %+v", next)
	}
	if !s.conns[2].cfg.Open() {
		t.Error("the set in force was changed")
	}
	if revoke(next, []bson.M{managedDoc(1), with(externalDoc(2), "password", "new")}) != nil {
		t.Error("a closed route was revoked again")
	}
}

func TestSteppedBack(t *testing.T) {
	start := time.Now()
	if steppedBack(start, start.Add(3*time.Second)) {
		t.Error("time that passed is not a step")
	}
	// Round(0) drops the monotonic reading, as a changed wall clock differs
	// from it
	if steppedBack(start.Round(0), start.Round(0).Add(-time.Hour)) {
		t.Error("without a monotonic reading nothing can be told")
	}
}
