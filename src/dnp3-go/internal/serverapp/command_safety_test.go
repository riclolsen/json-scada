package serverapp

import (
	"math"
	"testing"

	dnp3 "github.com/dscsystems/go-dnp3"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// Only the defined operations pass: a reserved code must not read as "off".
func TestCheckCROB(t *testing.T) {
	for code := range 256 {
		c := dnp3.ControlRelayOutputBlock{Code: dnp3.ControlCode(code)}
		op := code & 0x0F
		want := op >= 1 && op <= 4 && code&0xC0 != 0xC0
		if got := checkCROB(c).status == dnp3.CommandSuccess; got != want {
			t.Errorf("control code 0x%02X: accepted=%v, want %v", code, got, want)
		}
	}
}

func TestCheckSetpoint(t *testing.T) {
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if checkSetpoint(v).status != dnp3.CommandFormatError {
			t.Errorf("setpoint %v accepted", v)
		}
	}
	if checkSetpoint(-1e30).status != dnp3.CommandSuccess {
		t.Error("finite setpoint refused")
	}
}

// A malformed destination address must not land on a point.
func TestDestinationObjectAddress(t *testing.T) {
	cases := []struct {
		name  string
		doc   bson.M
		valid bool
		want  int
	}{
		{"missing", bson.M{}, false, -1},
		{"text", bson.M{"protocolDestinationObjectAddress": "A5"}, false, -1},
		{"fraction", bson.M{"protocolDestinationObjectAddress": 5.5}, false, -1},
		{"boolean", bson.M{"protocolDestinationObjectAddress": true}, false, -1},
		{"NaN", bson.M{"protocolDestinationObjectAddress": math.NaN()}, false, -1},
		{"out of range", bson.M{"protocolDestinationObjectAddress": 65541.0}, false, 65541},
		{"number", bson.M{"protocolDestinationObjectAddress": 5.0}, true, 5},
		{"numeric text", bson.M{"protocolDestinationObjectAddress": "5"}, true, 5},
		{"zero", bson.M{"protocolDestinationObjectAddress": int32(0)}, true, 0},
	}
	for _, c := range cases {
		d := DestinationFromDoc(c.doc)
		if d.ValidAddress() != c.valid || d.ObjectAddress != c.want {
			t.Errorf("%s: address %d valid=%v, want %d valid=%v", c.name, d.ObjectAddress, d.ValidAddress(), c.want, c.valid)
		}
	}
}
