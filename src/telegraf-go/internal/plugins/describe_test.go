package plugins

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// what the samples of telegraf look like, with their irregularities
const sample = `# Telegraf Configuration
#
# Environment variables can be used anywhere in this config file, simply surround
# them with ${}.


###############################################################################
#                            SERVICE INPUT PLUGINS                            #
###############################################################################


# Reads something
# from somewhere
[[inputs.demo]]
  ## Servers to read.
  ##   example: servers = ["no:1"]
  servers = ["tcp://127.0.0.1:1", # the first
     "tcp://127.0.0.1:2"]

  ## Shared help
  # username = "me"
  # password = "pw"
  ## Its own
  # realm = "r"

  # ratio = 1.0
  #level=5
  # enabled =
  use_sudo = false
  # interval = "10s"

  # percentiles = [
  #   50.0,
  #   99.9,
  # ]

  ## Nodes
  # nodes = [
  #   {name="a", id=1},
  #   {name="b", id=2, scale=0.5},
  # ]
  # [[inputs.demo.nodes]]
  #   name = "c"
  #   unit = "V"

  ## Commented group, whose settings are commented once more
  # [[inputs.demo.group]]
  ## Name of the group
  # title =
  # [inputs.demo.group.labels]
  #   ## A label
  #   # site = "x"

  # after = "top again"

  [inputs.demo.tls]
    ## Key
    key = "k"
  [[inputs.demo.query]]
    text = '''select
      1'''
`

func find(t *testing.T, list []Setting, path string) Setting {
	t.Helper()
	name, rest, more := strings.Cut(path, ".")
	for _, s := range list {
		if s.Name == name {
			if more {
				return find(t, s.Settings, rest)
			}
			return s
		}
	}
	t.Fatalf("no setting %s", path)
	return Setting{}
}

func TestParse(t *testing.T) {
	d, err := Parse(Inputs, "demo", sample)
	if err != nil {
		t.Fatal(err)
	}
	if d.Summary != "Reads something" || !d.Service {
		t.Errorf("%q %v", d.Summary, d.Service)
	}
	for path, want := range map[string]Setting{
		"servers":           {Type: List, Item: String, Active: true, Sample: `["tcp://127.0.0.1:1","tcp://127.0.0.1:2"]`, Help: "Servers to read.\n  example: servers = [\"no:1\"]"},
		"username":          {Type: String, Sample: `"me"`, Help: "Shared help"},
		"password":          {Type: String, Secret: true, Help: "Shared help"},
		"realm":             {Type: String, Sample: `"r"`, Help: "Its own"},
		"ratio":             {Type: Float, Sample: "1.0"},
		"level":             {Type: Int, Sample: "5"},
		"enabled":           {Type: Unknown},
		"percentiles":       {Type: List, Item: Float, Sample: "[50.0,99.9]"},
		"nodes.scale":       {Type: Float, Active: true, Sample: "0.5"},
		"nodes.unit":        {Type: String, Sample: `"V"`},
		"group.title":       {Type: Unknown, Help: "Name of the group"},
		"group.labels.site": {Type: String, Sample: `"x"`, Help: "A label"},
		"after":             {Type: String, Sample: `"top again"`},
		"tls.key":           {Type: String, Active: true, Sample: `"k"`, Help: "Key"},
		"query.text":        {Type: String, Active: true, Sample: `"select\n      1"`},
	} {
		got := find(t, d.Settings, path)
		got.Name = ""
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v\nwant %+v", path, got, want)
		}
	}
	if n := find(t, d.Settings, "nodes"); n.Type != Tables {
		t.Errorf("nodes: %+v", n)
	}
	for _, s := range d.Settings {
		if s.Name == "use_sudo" || s.Name == "interval" {
			t.Errorf("%s is offered", s.Name)
		}
	}
	if _, err := Parse(Inputs, "other", sample); err == nil {
		t.Error("a plugin that is not in the sample was described")
	}
}

func TestDefaultOfTheDriver(t *testing.T) {
	d, err := Parse(Inputs, "ping", "# Ping\n[[inputs.ping]]\n  # method = \"exec\"\n")
	if err != nil || find(t, d.Settings, "method").Sample != `"native"` {
		t.Error(d, err)
	}
}

func TestCoerce(t *testing.T) {
	d, _ := Parse(Inputs, "demo", sample)
	var config map[string]any
	dec := json.NewDecoder(strings.NewReader(`{"ratio":2,"level":2,"percentiles":[50,99.9],"nodes":[{"id":1,"scale":3}],"new":1}`))
	dec.UseNumber()
	if err := dec.Decode(&config); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(d.Coerce(config))
	if string(b) != `{"level":2,"new":1,"nodes":[{"id":1,"scale":3.0}],"percentiles":[50.0,99.9],"ratio":2.0}` {
		t.Errorf("%s", b)
	}
}

func TestParseList(t *testing.T) {
	names, refused := ParseList(Inputs, "Deprecated: x\ninputs.cpu\ninputs.exec\n  inputs.modbus (deprecated)\noutputs.http\n")
	if !slices.Equal(names, []string{"cpu", "modbus"}) || refused != 1 {
		t.Error(names, refused)
	}
}

func TestSecretNames(t *testing.T) {
	for _, s := range []string{"password", "Pass_Word", "tls_key_pwd", "token", "access_key_id", "api-key", "X-API-Key", "Authorization",
		"community", "dsn", "data_source_name", "credentials_file", "bearer_token", "client_secret", "kube_config"} {
		if !IsSecret(s) {
			t.Errorf("%s is not a secret", s)
		}
	}
	for _, s := range []string{"username", "tls_key", "tls_cert", "private_key", "token_url", "partition_key", "auth_method", "password_policy", "topic"} {
		if IsSecret(s) {
			t.Errorf("%s is a secret", s)
		}
	}
}
