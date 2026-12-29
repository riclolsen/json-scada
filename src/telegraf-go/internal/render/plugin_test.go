package render

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"telegraf-go/internal/child"
	"telegraf-go/internal/config"
	"telegraf-go/internal/plugins"
)

func parse(t *testing.T, number int, options string) config.Connection {
	t.Helper()
	o, err := config.ParseOptions(options)
	if err != nil {
		t.Fatal(err)
	}
	return config.Connection{Number: number, Options: o}
}

func anyInput(plugin, settings string) string {
	return `{"version":1,"mode":"managed","input":{"plugin":"` + plugin + `","intervalMs":10000,"config":` + settings + `},"mapping":{"namespace":"N"}}`
}

func anyOutput(plugin, settings string) string {
	return `{"version":1,"mode":"output","output":{"plugin":"` + plugin + `","config":` + settings + `},"source":{"intervalMs":5000}}`
}

func TestPlugin(t *testing.T) {
	c := parse(t, 7, anyInput("http", `{"urls":["http://h/$a"],"password":{"@secret":"web"},"n":1,"f":2,"tables":[{"x":[1,2]},{"x":[]}],"headers":{"A":"b"}}`))
	d := plugins.Description{Settings: []plugins.Setting{{Name: "f", Type: plugins.Float}}}
	f, err := Plugin(c, "127.0.0.1:9", d)
	if err != nil {
		t.Fatal(err)
	}
	text := string(f.Text)
	for _, want := range []string{`password = "${JS_TG_SECRET_7_V1}"`, `urls = ["${JS_TG_SECRET_7_V2}"]`, "n = 1\n", "f = 2.0\n",
		"[[inputs.http.tables]]", "[inputs.http.headers]", `alias = "c7"`, `js_connection = "7"`, `precision = "1ms"`} {
		if !strings.Contains(text, want) {
			t.Errorf("no %s in\n%s", want, text)
		}
	}
	if f.Secrets["JS_TG_SECRET_7_V1"] != "web" || f.Texts["JS_TG_SECRET_7_V2"] != "http://h/$a" || strings.Contains(text, "fieldinclude") {
		t.Errorf("%+v\n%s", f, text)
	}
	if _, err := Plugin(managed(t, 1, "mem", "{}"), "x", d); err == nil {
		t.Error("an input of the catalog was rendered")
	}
}

// TestEveryPlugin has the executable of JS_TELEGRAF_BIN take the configuration
// that its own samples suggest, for each plugin that is offered.
func TestEveryPlugin(t *testing.T) {
	bin := os.Getenv("JS_TELEGRAF_BIN")
	if bin == "" {
		t.Skip("JS_TELEGRAF_BIN is not set")
	}
	ctx := context.Background()
	dir := t.TempDir()
	// what tells of a wrong file, not of a target or a host without something
	wrong := regexp.MustCompile(`cannot unmarshal|were not used|Error parsing`)
	// samples that are wrong for this plugin or for this system
	known := regexp.MustCompile(`^(win_.*|timestream)$`)
	slots := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for _, kind := range []string{plugins.Inputs, plugins.Outputs} {
		out, err := child.Run(ctx, bin, "plugins", kind)
		if err != nil {
			t.Fatal(err)
		}
		names, _ := plugins.ParseList(kind, out)
		if len(names) < 50 {
			t.Fatalf("%d %s", len(names), kind)
		}
		for _, name := range names {
			wg.Go(func() {
				slots <- struct{}{}
				defer func() { <-slots }()
				if err := checkPlugin(ctx, bin, dir, kind, name); err != nil {
					if wrong.MatchString(err.Error()) && !known.MatchString(name) {
						t.Errorf("%s.%s: %v", kind, name, err)
					} else {
						t.Logf("%s.%s: %v", kind, name, err)
					}
				}
			})
		}
	}
	wg.Wait()
}

// values are the samples of the settings a plugin usually needs.
func values(list []plugins.Setting) map[string]any {
	out := map[string]any{}
	for _, s := range list {
		if !s.Active {
			continue
		}
		var v any
		d := json.NewDecoder(strings.NewReader(s.Sample))
		d.UseNumber()
		switch {
		case s.Secret && s.Type == plugins.List:
			out[s.Name] = []any{map[string]any{plugins.SecretKey: "x"}}
		case s.Secret:
			out[s.Name] = map[string]any{plugins.SecretKey: "x"}
		case s.Sample != "" && d.Decode(&v) == nil:
			out[s.Name] = v
		case s.Type == plugins.Table:
			out[s.Name] = values(s.Settings)
		case s.Type == plugins.Tables:
			out[s.Name] = []any{values(s.Settings)}
		}
	}
	return out
}

func checkPlugin(ctx context.Context, bin, dir, kind, name string) error {
	sample, err := child.Run(ctx, bin, "config", "--section-filter", kind, "--"+strings.TrimSuffix(kind, "s")+"-filter", name)
	if err != nil {
		return err
	}
	d, err := plugins.Parse(kind, name, sample)
	if err != nil {
		return err
	}
	settings, err := json.Marshal(values(d.Settings))
	if err != nil {
		return err
	}
	text := anyInput(name, string(settings))
	if kind == plugins.Outputs {
		text = anyOutput(name, string(settings))
	}
	o, err := config.ParseOptions(text)
	if err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}
	f, err := Plugin(config.Connection{Number: 1, Options: o}, "127.0.0.1:1", d)
	if err != nil {
		return err
	}
	env := []string{TokenEnv(1) + "=x"}
	for k := range f.Secrets {
		env = append(env, k+"=x")
	}
	for k, v := range f.Texts {
		env = append(env, k+"="+v)
	}
	files, err := child.WriteConfig(dir, f.Text)
	if err != nil {
		return err
	}
	// a few plugins look for their target already here
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return child.Check(ctx, bin, files.Config, env)
}
