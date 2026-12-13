package serverapp

import (
	"reflect"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestSameAddressSpace(t *testing.T) {
	cases := []struct {
		a, b int
		want bool
	}{
		{30, 32, true}, {1, 2, true}, {10, 11, true}, {40, 42, true},
		{30, 1, false}, {12, 12, true}, {12, 10, false}, {41, 30, false}, {41, 40, false},
	}
	for _, c := range cases {
		if got := sameAddressSpace(c.a, c.b); got != c.want {
			t.Errorf("sameAddressSpace(%d, %d) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestFamilyGroups(t *testing.T) {
	if got := familyGroups(10); !reflect.DeepEqual(got, []int{10, 11}) {
		t.Errorf("familyGroups(10) = %v", got)
	}
	if got := familyGroups(40); !reflect.DeepEqual(got, []int{40, 42}) {
		t.Errorf("familyGroups(40) = %v", got)
	}
	if got := familyGroups(12); !reflect.DeepEqual(got, []int{12}) {
		t.Errorf("familyGroups(12) = %v", got)
	}
}

func TestSourceFieldKeepsType(t *testing.T) {
	tag := bson.M{"protocolSourceObjectAddress": "ns=2;s=SP1", "protocolSourceASDU": "Int16", "protocolSourceCommonAddress": 41.0}
	if v := sourceField(tag, "protocolSourceObjectAddress"); v != "ns=2;s=SP1" {
		t.Errorf("object address = %v", v)
	}
	if v := sourceField(tag, "protocolSourceASDU"); v != "Int16" {
		t.Errorf("ASDU = %v", v)
	}
	if v := sourceField(tag, "protocolSourceCommonAddress"); v != 41.0 {
		t.Errorf("common address = %v", v)
	}
	if v := sourceField(tag, "protocolSourceCommandDuration"); v != 0.0 {
		t.Errorf("missing field = %v", v)
	}
}
