package drv

import (
	"slices"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestKeepRunningIsAnInstanceSetting(t *testing.T) {
	conns := []bson.M{{"name": "A", "keepProtocolRunningWhileInactive": true}, {"name": "B"}}
	for _, inst := range []bson.M{nil, {}, {"keepProtocolRunningWhileInactive": false}} {
		if keep, ignored := keepRunning(inst, "n1", conns); keep || !slices.Equal(ignored, []string{"A"}) {
			t.Errorf("%v: %v %v", inst, keep, ignored)
		}
	}
	if keep, ignored := keepRunning(bson.M{"keepProtocolRunningWhileInactive": true}, "n1", conns); !keep || ignored != nil {
		t.Errorf("%v %v", keep, ignored)
	}
	inst := bson.M{"keepProtocolRunningWhileInactive": true, "nodeNames": bson.A{"n2"}}
	if keep, _ := keepRunning(inst, "n1", conns); keep {
		t.Error("kept running on a node that may not run the instance")
	}
}
