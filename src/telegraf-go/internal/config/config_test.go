package config

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"telegraf-go/internal/catalog"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const (
	managedOK  = `{"version":1,"mode":"managed","input":{"plugin":"mem","intervalMs":10000},"mapping":{"namespace":"N"}}`
	externalOK = `{"version":1,"mode":"external","mapping":{"namespace":"N","rules":[{"measurement":"m","fields":{"f":{}}}]}}`
)

func netResponse(extra, rules string) string {
	return `{"version":1,"mode":"managed","input":{"plugin":"net_response","intervalMs":10000,"settings":{` + extra + `}},"mapping":{"namespace":"N"` + rules + `}}`
}

func TestDefaults(t *testing.T) {
	o, err := ParseOptions(netResponse(`"address":"host:80"`, ""))
	if err != nil {
		t.Fatal(err)
	}
	f := o.Mapping.Rules[0].Fields["result_code"]
	if f.Type != catalog.Digital || f.TrueValues[0] != json.Number("0") || *f.AlarmState != 0 || f.StateTextTrue != "REACHABLE" {
		t.Errorf("result_code must be a digital by default: %+v", f)
	}
	if o.Limits != (Limits{500, 100, 60000, 60000}) || o.Mapping.Quality != QualityAssumeGood {
		t.Errorf("%+v", o)
	}
	if o.Input.Settings["timeoutMs"] != int64(1000) && o.Input.Settings["timeoutMs"] != json.Number("1000") {
		t.Errorf("timeout default: %#v", o.Input.Settings["timeoutMs"])
	}
}

// A type that differs from the profile takes nothing from it.
func TestOverrideType(t *testing.T) {
	o, err := ParseOptions(netResponse(`"address":"h:1"`, `,"rules":[{"measurement":"net_response","identityTags":["server","port","protocol"],"fields":{"result_code":{"type":"analog"}}}]`))
	if err != nil {
		t.Fatal(err)
	}
	if f := o.Mapping.Rules[0].Fields["result_code"]; f.TrueValues != nil || f.AlarmState != nil {
		t.Errorf("%+v", f)
	}
}

func TestRejects(t *testing.T) {
	sub := func(base, old, new string) string {
		if !strings.Contains(base, old) {
			t.Fatalf("bad case: %s not in %s", old, base)
		}
		return strings.Replace(base, old, new, 1)
	}
	field := func(def string) string { return sub(externalOK, `"f":{}`, `"f":`+def) }
	rules := func(fields, tags string) string {
		return netResponse(`"address":"h:1"`, `,"rules":[{"measurement":"net_response","identityTags":[`+tags+`],"fields":{`+fields+`}}]`)
	}
	const tags = `"server","port","protocol"`
	for text, want := range map[string]string{
		``:               "empty",
		`[]`:             "invalid options",
		managedOK + `{}`: "after",
		sub(managedOK, `"version":1`, `"version":2`):                                         "version",
		sub(managedOK, `"version":1`, `"version":1,"url":"x"`):                               "unknown field",
		sub(managedOK, `"mode":"managed"`, `"mode":"auto"`):                                  "mode",
		sub(managedOK, `"mem"`, `"exec"`):                                                    "unsupported input",
		sub(managedOK, `10000`, `500`):                                                       "intervalMs",
		sub(managedOK, `10000`, `30000`):                                                     "three times",
		sub(managedOK, `10000}`, `10000,"settings":{"commands":["x"]}}`):                     "unsupported setting",
		sub(managedOK, `10000}`, `10000,"command":"x"}`):                                     "unknown field",
		sub(managedOK, `"namespace":"N"`, `"namespace":""`):                                  "namespace",
		sub(managedOK, `"N"`, `"N","groups":["a","b","c","d"]`):                              "groups",
		sub(managedOK, `"N"`, `"N","quality":"field"`):                                       "quality",
		sub(managedOK, `"N"}`, `"N"},"limits":{"maxPoints":-1}`):                             "maxPoints",
		netResponse(``, ""):                                                                  "address",
		netResponse(`"address":"nohost"`, ""):                                                "host:port",
		netResponse(`"address":"h:1","timeoutMs":1.5`, ""):                                   "integer",
		rules(`"result_code":{}`, `"server","port"`):                                         "protocol",
		rules(`"result_code":{}`, tags+`,"result"`):                                          "changes",
		rules(`"result_type":{}`, tags):                                                      "no supported field",
		rules(`"*":{}`, tags):                                                                "no supported field",
		sub(externalOK, `"mapping"`, `"input":{"plugin":"mem","intervalMs":1000},"mapping"`): "no input",
		sub(externalOK, `[{"measurement":"m","fields":{"f":{}}}]`, `[]`):                     "mapping.rules",
		sub(externalOK, `"measurement":"m",`, ``):                                            "no measurement",
		sub(externalOK, `{"f":{}}}]`, `{"f":{}}},{"measurement":"m","fields":{"f":{}}}]`):    "two rules",
		sub(externalOK, `"fields"`, `"identityTags":["js_connection"],"fields"`):             "reserved",
		sub(externalOK, `"fields"`, `"identityTags":["a","a"],"fields"`):                     "repeated",
		sub(externalOK, `{"f":{}}`, `{}`):                                                    "no fields",
		field(`{"type":"json"}`):                                                             "unknown type",
		field(`{"script":"x"}`):                                                              "unknown field",
		field(`{"trueValues":[1]}`):                                                          "need type",
		field(`{"type":"digital","trueValues":[]}`):                                          "empty",
		field(`{"type":"digital","trueValues":[1,"a"]}`):                                     "mixes",
		field(`{"type":"digital","trueValues":[true]}`):                                      "numbers or strings",
		field(`{"type":"digital","alarmState":4}`):                                           "alarmState",
		field(`{"type":"digital","unit":"%"}`):                                               "unit",
	} {
		if _, err := ParseOptions(text); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", text, err, want)
		}
	}
}

func external(n any, extra bson.M) bson.M {
	d := bson.M{"protocolConnectionNumber": n, "name": "E", "enabled": true, "commandsEnabled": false,
		"options": externalOK, "ipAddressLocalBind": "0.0.0.0:51940", "username": "u", "password": "secret-pw",
		"localCertFilePath": "c.pem", "privateKeyFilePath": "k.pem"}
	for k, v := range extra {
		d[k] = v
	}
	return d
}

func TestConnection(t *testing.T) {
	c, err := ParseConnection(external(int32(4102), bson.M{"ipAddresses": bson.A{"10.0.0.1", "::1"}}))
	if err != nil || c.Number != 4102 || !c.Open() || len(c.AllowedIPs) != 2 {
		t.Fatal(c, err)
	}
	if c, err := ParseConnection(external(1.0, bson.M{"password": ""})); err != nil || c.Open() {
		t.Error("a route without password must be closed:", err)
	}
	for name, extra := range map[string]bson.M{
		"commands":         {"commandsEnabled": true},
		"number":           {"protocolConnectionNumber": 1.5},
		"no bind":          {"ipAddressLocalBind": ""},
		"bind host name":   {"ipAddressLocalBind": "localhost:1"},
		"plain public":     {"localCertFilePath": "", "privateKeyFilePath": ""},
		"cert without key": {"privateKeyFilePath": ""},
		"no TLS version":   {"allowTLSv12": false, "allowTLSv13": false},
		"allowed address":  {"ipAddresses": bson.A{"example.com"}},
		"options":          {"options": "{}"},
	} {
		_, err := ParseConnection(external(4102.0, extra))
		if err == nil {
			t.Errorf("%s accepted", name)
		} else if strings.Contains(err.Error(), "secret-pw") {
			t.Errorf("%s: password in the error", name)
		}
	}
	loopback := bson.M{"ipAddressLocalBind": "127.0.0.1:1", "localCertFilePath": "", "privateKeyFilePath": ""}
	if _, err := ParseConnection(external(1.0, loopback)); err != nil {
		t.Error("plain HTTP on loopback:", err)
	}
}

func TestInstance(t *testing.T) {
	managed := bson.M{"protocolConnectionNumber": 4101.0, "name": "M", "enabled": true, "options": managedOK}
	bad := bson.M{"protocolConnectionNumber": 4103.0, "name": "B", "enabled": true, "options": "{"}
	off := bson.M{"protocolConnectionNumber": 4104.0, "name": "O", "enabled": false, "options": "{"}
	numbers := func(c []Connection) (n []int) {
		for _, x := range c {
			n = append(n, x.Number)
		}
		return
	}

	conns, l, errs := ParseInstance([]bson.M{managed, external(4102.0, nil), bad, off})
	if !slices.Equal(numbers(conns), []int{4101, 4102}) || l == nil || l.Bind != "0.0.0.0:51940" || len(errs) != 1 {
		t.Error(numbers(conns), l, errs)
	}
	conns, l, errs = ParseInstance([]bson.M{managed, external(4102.0, nil), external(4105.0, bson.M{"ipAddressLocalBind": "0.0.0.0:1"})})
	if !slices.Equal(numbers(conns), []int{4101}) || l != nil || len(errs) != 1 {
		t.Error("listeners that disagree:", numbers(conns), l, errs)
	}
	conns, _, errs = ParseInstance([]bson.M{managed, external(4101.0, nil)})
	if len(conns) != 0 || len(errs) != 2 {
		t.Error("duplicate number:", numbers(conns), errs)
	}
}

// The UI reads the schema: keep it in step with the code.
func TestSchemaDrift(t *testing.T) {
	b, err := os.ReadFile("../../schema/options.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var s map[string]any
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	at := func(path string) []string {
		var v any = s
		for _, k := range strings.Split(path, ".") {
			v = v.(map[string]any)[k]
		}
		var out []string
		switch x := v.(type) {
		case []any:
			for _, e := range x {
				out = append(out, e.(string))
			}
		case map[string]any:
			for k := range x {
				out = append(out, k)
			}
		}
		slices.Sort(out)
		return out
	}
	same := func(path string, want ...string) {
		slices.Sort(want)
		if got := at(path); !slices.Equal(got, want) {
			t.Errorf("%s: %v, code has %v", path, got, want)
		}
	}
	same("$defs.profile.enum", catalog.Plugins()...)
	same("properties.mode.enum", Managed, External, Output)
	same("properties.mapping.properties.quality.enum", QualityAssumeGood)
	same("$defs.field.properties.type.enum", catalog.Analog, catalog.Digital, catalog.String)
	keys := func(v any) (out []string) {
		b, _ := json.Marshal(v)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		for k := range m {
			out = append(out, k)
		}
		return
	}
	one, two := 1, "x"
	same("properties", keys(Options{Input: &Input{}, Output: &Target{}, Source: &Source{}})...)
	same("properties.limits.properties", keys(Limits{})...)
	same("properties.mapping.properties", keys(Mapping{})...)
	same("$defs.rule.properties", keys(Rule{})...)
	same("$defs.field.properties", keys(catalog.Field{Type: two, Unit: two, TrueValues: []any{one}, StateTextTrue: two, StateTextFalse: two, AlarmState: &one})...)
}
