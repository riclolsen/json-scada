/*
 * IEC 60870-5-101/104 server drivers for {json:scada} - command confirmation relay tests
 */

package srvapp

import (
	"testing"

	"github.com/riclolsen/go-iecp5/asdu"
	"go.mongodb.org/mongo-driver/v2/bson"

	"iec60870-5/internal/model"
)

// TestConfirmationOf checks how the state of a queued command is read.
func TestConfirmationOf(t *testing.T) {
	yes, no := true, false
	cases := []struct {
		name string
		doc  bson.M
		out  cmdOutcome
		term *bool
	}{
		{"queued", bson.M{}, cmdWaiting, nil},
		{"delivered only", bson.M{"delivered": true}, cmdWaiting, nil},
		{"not connected", bson.M{"cancelReason": "not connected"}, cmdCancelled, nil},
		{"ACT_CON +", bson.M{"delivered": true, "ack": true}, cmdConfirmed, nil},
		{"ACT_CON -", bson.M{"delivered": true, "ack": false}, cmdRefused, nil},
		{"ACT_CON + ACT_TERM +", bson.M{"ack": true, "actTerm": true}, cmdConfirmed, &yes},
		{"ACT_TERM - alone", bson.M{"ack": false, "actTerm": false}, cmdRefused, &no},
	}
	for _, c := range cases {
		out, _, term := confirmationOf(c.doc)
		if out != c.out || (term == nil) != (c.term == nil) || (term != nil && *term != *c.term) {
			t.Errorf("%s: got %v %v, want %v %v", c.name, out, term, c.out, c.term)
		}
	}
}

// TestSelectAtSource checks that the execute of a select confirmed by the RTU
// is told so, and a local select is not.
func TestSelectAtSource(t *testing.T) {
	srv := &Conn{}
	var l asdu.Connect = nil
	srv.selectPointAtSource(l, 10, asdu.C_SC_NA_1, 1)
	if ok, at := srv.takeSelectAt(l, 10, asdu.C_SC_NA_1, 1); !ok || !at {
		t.Fatalf("select at source: %v %v", ok, at)
	}
	srv.selectPoint(l, 10, asdu.C_SC_NA_1, 1)
	if ok, at := srv.takeSelectAt(l, 10, asdu.C_SC_NA_1, 1); !ok || at {
		t.Fatalf("local select: %v %v", ok, at)
	}
	var cfg model.ConnCfg
	if cfg.LocalSelectConfirmVal() {
		t.Fatal("localSelectConfirm must default to false")
	}
}
