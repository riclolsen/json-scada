package selfcheck

import (
	"context"
	"os"
	"testing"

	"telegraf-go/internal/catalog"
)

// The stock agent of JS_TELEGRAF_BIN takes every input of the catalog.
func TestRun(t *testing.T) {
	bin := os.Getenv("JS_TELEGRAF_BIN")
	if bin == "" {
		t.Skip("JS_TELEGRAF_BIN is not set")
	}
	report, err := Run(context.Background(), bin)
	if err != nil {
		t.Fatalf("%v\n%v", err, report)
	}
	if len(report) != len(catalog.Plugins())+1 {
		t.Errorf("report: %v", report)
	}
}
