package config

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Only the host administrator can drop the certificate of an open listener.
func TestPlainHTTP(t *testing.T) {
	doc := bson.M{
		"protocolConnectionNumber": float64(1),
		"ipAddressLocalBind":       "0.0.0.0:51940",
		"options": `{"version":1,"mode":"external","mapping":{"namespace":"N",` +
			`"rules":[{"measurement":"m","fields":{"f":{}}}]},"limits":{}}`,
	}
	if _, err := ParseConnection(doc); err == nil {
		t.Error("plain HTTP off loopback was accepted")
	}
	AllowPlainHTTP = true
	defer func() { AllowPlainHTTP = false }()
	if _, err := ParseConnection(doc); err != nil {
		t.Error(err)
	}
}
