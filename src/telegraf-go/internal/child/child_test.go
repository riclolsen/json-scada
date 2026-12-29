package child

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestParseVersion(t *testing.T) {
	for out, ok := range map[string]bool{
		"Telegraf 1.40.0 (git: HEAD@abc)": true,
		"Telegraf 1.41.2":                 true,
		"Telegraf 2.0.0":                  true,
		"Telegraf 1.39.9":                 false,
		"Telegraf 0.99.0":                 false,
		"something else":                  false,
	} {
		if _, err := ParseVersion(out); (err == nil) != ok {
			t.Errorf("ParseVersion(%q) error = %v", out, err)
		}
	}
}

func TestEmptyVariable(t *testing.T) {
	err := Check(context.Background(), "/does/not/exist", "x", []string{"JS_TG_TOKEN_1="})
	if err == nil || !strings.Contains(err.Error(), "empty") {
		t.Errorf("error = %v", err)
	}
}

func TestExecutablePath(t *testing.T) {
	if _, err := Executable("telegraf"); err == nil {
		t.Error("a relative path was accepted")
	}
	if _, err := Executable(t.TempDir()); err == nil {
		t.Error("a directory was accepted")
	}
}

func TestPrivateConfig(t *testing.T) {
	f, err := WriteConfig(t.TempDir(), []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(f.Config)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Errorf("mode %v", st.Mode())
	}
}

func TestReadLines(t *testing.T) {
	var lines []string
	readLines(strings.NewReader("a\n"+strings.Repeat("x", 3*maxLine)+"\nb"), func(s string) {
		lines = append(lines, s)
	})
	if len(lines) != 3 || lines[0] != "a" || len(lines[1]) != maxLine || lines[2] != "b" {
		t.Errorf("got %d lines", len(lines))
	}
}
