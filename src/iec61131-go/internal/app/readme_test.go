/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package app

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestReadmeDocumentsEveryConfigKey keeps README.md in step with the code:
// every key Normalize reads must appear in it, in backticks, and be listed
// in ConfigKeys (or be a common key).
func TestReadmeDocumentsEveryConfigKey(t *testing.T) {
	src, err := os.ReadFile("config.go")
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	keys := regexp.MustCompile(`drv\.\w+\(doc, "([A-Za-z0-9]+)"`).FindAllStringSubmatch(string(src), -1)
	if len(keys) < 12 {
		t.Fatalf("found only %d configuration keys in config.go; the pattern no longer matches the code", len(keys))
	}
	listed := map[string]bool{"protocolConnectionNumber": true, "name": true, "enabled": true, "commandsEnabled": true}
	for _, k := range ConfigKeys {
		listed[k] = true
	}
	for _, m := range keys {
		if !strings.Contains(string(readme), "`"+m[1]+"`") {
			t.Errorf("config key %q is read by config.go but not documented in README.md", m[1])
		}
		if !listed[m[1]] {
			t.Errorf("config key %q is read by config.go but missing from ConfigKeys", m[1])
		}
	}
}
