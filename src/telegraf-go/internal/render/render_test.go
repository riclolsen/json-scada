package render

import (
	"context"
	"flag"
	"os"
	"strings"
	"testing"

	"telegraf-go/internal/child"
	"telegraf-go/internal/config"
	"telegraf-go/internal/secrets"
)

var update = flag.Bool("update", false, "rewrite the golden file")

func managed(t *testing.T, number int, plugin, settings string) config.Connection {
	t.Helper()
	o, err := config.ParseOptions(`{"version":1,"mode":"managed","input":{"plugin":"` + plugin +
		`","intervalMs":10000,"settings":` + settings + `},"mapping":{"namespace":"N"},"limits":{}}`)
	if err != nil {
		t.Fatal(err)
	}
	return config.Connection{Number: number, Options: o}
}

func all(t *testing.T) []config.Connection {
	return []config.Connection{
		managed(t, 4104, "net_response", `{"address":"127.0.0.1:502"}`),
		managed(t, 4101, "mem", `{}`),
		managed(t, 4103, "disk", `{}`),
		managed(t, 4102, "cpu", `{}`),
		managed(t, 4105, "mem", `{}`),
		managed(t, 4106, "mongodb", `{"uriSecret":"monitor"}`),
		managed(t, 4107, "snmp", `{"secret":"switch"}`),
		managed(t, 4108, "snmp_oids", `{"secret":"ups","oids":["charge=1.3.6.1.2.1.33.1.2.4.0"]}`),
	}
}

// the agents of the SNMP connections: their secrets never reach the file
var agents = map[int]secrets.SNMPAgent{
	4107: {Agent: "udp://10.0.0.1:161", Version: 3, SecName: "monitor", AuthProtocol: "SHA", AuthPassword: "authpass123", PrivProtocol: "AES", PrivPassword: "privpass123"},
	4108: {Agent: "udp://10.0.0.2:161", Version: 2, Community: "s3cretcommunity"},
}

func TestGolden(t *testing.T) {
	got, err := Config(all(t), "127.0.0.1:43127", agents)
	if err != nil {
		t.Fatal(err)
	}
	const file = "testdata/telegraf.conf"
	if *update {
		if err := os.WriteFile(file, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != strings.ReplaceAll(string(want), "\r\n", "\n") {
		t.Errorf("configuration differs from %s:\n%s", file, got)
	}
}

// TestStockTelegraf has the executable of JS_TELEGRAF_BIN accept every profile.
func TestStockTelegraf(t *testing.T) {
	bin := os.Getenv("JS_TELEGRAF_BIN")
	if bin == "" {
		t.Skip("JS_TELEGRAF_BIN is not set")
	}
	conns := all(t)
	file, err := Config(conns, "127.0.0.1:43127", agents)
	if err != nil {
		t.Fatal(err)
	}
	var env []string
	for _, c := range conns {
		env = append(env, TokenEnv(c.Number)+`=t"o\ken`)
	}
	env = append(env, SecretEnv(4106)+"=mongodb://mon:p%40ss@127.0.0.1:27017/?authSource=admin")
	for _, v := range []string{"10.0.0.1", "10.0.0.2", "authpass123", "privpass123", "s3cretcommunity"} {
		if strings.Contains(string(file), v) {
			t.Errorf("%s is in the file", v)
		}
	}
	for n, a := range agents {
		for part, v := range map[string]string{PartAgent: a.Agent, PartCommunity: a.Community, PartName: a.SecName, PartAuth: a.AuthPassword, PartPriv: a.PrivPassword} {
			if v != "" {
				env = append(env, SecretEnv(n, part)+"="+v)
			}
		}
	}
	files, err := child.WriteConfig(t.TempDir(), file)
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Check(context.Background(), bin, files.Config, env); err != nil {
		t.Errorf("telegraf refuses the configuration: %v\n%s", err, file)
	}
}

func TestRefused(t *testing.T) {
	if _, err := Config(nil, "127.0.0.1:1", nil); err == nil {
		t.Error("an empty configuration was rendered")
	}
	// Telegraf would expand the variable
	c := managed(t, 1, "net_response", `{"address":"h:80"}`)
	c.Options.Input.Settings["address"] = "${HOME}:80"
	if _, err := Config([]config.Connection{c}, "127.0.0.1:1", nil); err == nil {
		t.Error("an environment reference in a setting was rendered")
	}
}
