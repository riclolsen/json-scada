package child

import (
	"path/filepath"
	"testing"
)

func TestDefaultPaths(t *testing.T) {
	dir := filepath.FromSlash("/opt/json-scada/bin")
	for goos, last := range map[string]string{
		"linux":   "/usr/bin/telegraf",
		"windows": "/opt/json-scada/platform-windows/telegraf-runtime/telegraf.exe",
	} {
		got := defaultPaths(goos, dir)
		if len(got) != 2 || filepath.Dir(got[0]) != dir || filepath.ToSlash(got[1]) != last {
			t.Errorf("%s: %v", goos, got)
		}
	}
}
