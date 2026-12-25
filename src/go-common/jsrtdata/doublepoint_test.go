package jsrtdata

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestDoublePointStateOf(t *testing.T) {
	for _, c := range []struct {
		name string
		doc  bson.M
		want int
	}{
		{"no state", bson.M{"value": 1.0}, -1},
		{"null state", bson.M{"value": 1.0, "doublePointState": nil}, -1},
		{"off", bson.M{"value": 0.0, "doublePointState": 1.0}, 1},
		{"on", bson.M{"value": 1.0, "doublePointState": 2.0}, 2},
		{"on, stored as int", bson.M{"value": 1.0, "doublePointState": int32(2)}, 2},
		{"intermediate", bson.M{"value": 1.0, "doublePointState": 0.0}, 0},
		{"faulty", bson.M{"value": 0.0, "doublePointState": 3.0}, 3},
		{"value changed to on by the operator", bson.M{"value": 1.0, "doublePointState": 1.0}, -1},
		{"value changed to off by the operator", bson.M{"value": 0.0, "doublePointState": 2.0}, -1},
		{"substituted", bson.M{"value": 0.0, "doublePointState": 3.0, "substituted": true}, -1},
		{"out of range", bson.M{"value": 0.0, "doublePointState": 7.0}, -1},
	} {
		if got := DoublePointStateOf(c.doc); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}
