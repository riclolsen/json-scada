package manager

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestCheckInstance(t *testing.T) {
	doc := func(enabled, keep bool, nodes ...any) bson.M {
		return bson.M{"protocolDriver": "TELEGRAF", "protocolDriverInstanceNumber": 1.0, "enabled": enabled,
			"keepProtocolRunningWhileInactive": keep, "nodeNames": bson.A(nodes)}
	}
	if err := CheckInstance(doc(true, false), "n1"); err != nil {
		t.Error(err)
	}
	for name, d := range map[string]bson.M{
		"disabled":     doc(false, false),
		"other node":   doc(true, false, "n2"),
		"keep running": doc(true, true),
	} {
		if CheckInstance(d, "n1") == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
