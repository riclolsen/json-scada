package config

import (
	"encoding/json"
	"os"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// The server validates connections before saving them, in JavaScript. Both
// must agree on these cases.
func TestSharedValidationCases(t *testing.T) {
	text, err := os.ReadFile("../../testdata/validation.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name       string
		Valid      bool
		Connection map[string]any
	}
	if err := json.Unmarshal(text, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		doc := bson.M{}
		for k, v := range c.Connection {
			if list, ok := v.([]any); ok {
				v = bson.A(list)
			}
			doc[k] = v
		}
		_, err := ParseConnection(doc)
		if (err == nil) != c.Valid {
			t.Errorf("%s: valid %v, got %v", c.Name, c.Valid, err)
		}
	}
}
