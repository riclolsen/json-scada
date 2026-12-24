package serverapp

// Source transparency: DNP3 flags from the quality the source sent.

import (
	"testing"

	dnp3 "github.com/dscsystems/go-dnp3"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestSourceFlags(t *testing.T) {
	cases := []struct {
		name string
		doc  bson.M
		want dnp3.Flags
		dp   int
		ok   bool
	}{
		{"legacy point keeps the old rule", bson.M{"invalid": true}, dnp3.CommLost, -1, false},
		{"good", bson.M{"invalidAtSource": false}, dnp3.Online, -1, true},
		{"IV from source", bson.M{"invalid": true, "invalidAtSource": true}, 0, -1, true},
		{"NT from source", bson.M{"invalid": true, "invalidAtSource": false, "notTopicalAtSource": true}, dnp3.Online | dnp3.CommLost, -1, true},
		{"link lost / stale", bson.M{"invalid": true, "invalidAtSource": false}, dnp3.Online | dnp3.CommLost, -1, true},
		{"SB from source", bson.M{"invalidAtSource": false, "substitutedAtSource": true}, dnp3.Online | dnp3.RemoteForced, -1, true},
		{"SB by the operator", bson.M{"invalidAtSource": false, "substituted": true}, dnp3.Online | dnp3.LocalForced, -1, false},
		{"no longer a double point", bson.M{"invalidAtSource": false, "doublePointState": nil}, dnp3.Online, -1, true},
		{"operator's value against the source state", bson.M{"value": 0.0, "invalidAtSource": false, "doublePointState": 2.0}, dnp3.Online, -1, true},
		{"OV", bson.M{"invalid": true, "invalidAtSource": false, "overflow": true}, dnp3.Online | dnp3.OverRange, -1, true},
		{"DP 11", bson.M{"invalid": true, "transient": true, "invalidAtSource": false, "doublePointState": 3.0}, dnp3.Online, 3, true},
	}
	for _, c := range cases {
		f, dp, ok := sourceFlags(c.doc, true, dnp3.OverRange)
		if f != c.want || dp != c.dp || ok != c.ok {
			t.Errorf("%s: flags %v dp %d ok %v, want %v %d %v", c.name, f, dp, ok, c.want, c.dp, c.ok)
		}
	}
}
