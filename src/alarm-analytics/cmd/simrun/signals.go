package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"alarm-analytics/internal/sim"
)

const pgTime = "2006-01-02 15:04:05.000Z07:00"

// runSignals writes analog histories in the format of COPY hist FROM ... CSV.
func runSignals(args []string) error {
	fs := flag.NewFlagSet("signals", flag.ExitOnError)
	out := fs.String("out", "", "folder to create (required)")
	seed := fs.Uint64("seed", 1, "seed")
	pairs := fs.Int("pairs", 50, "pairs of signals that measure the same quantity")
	days := fs.Int("days", 30, "length of the histories")
	begin := fs.String("start", "2026-05-01", "first day")
	_ = fs.Parse(args)
	if *out == "" || *pairs < 1 || *days < 1 {
		return errors.New("signals: -out is required, -pairs and -days must be positive")
	}
	start, err := time.Parse(time.DateOnly, *begin)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	f, err := os.Create(filepath.Join(*out, "hist.csv"))
	if err != nil {
		return err
	}
	w := bufio.NewWriterSize(f, 1<<20)
	n := 0
	ans, err := sim.Signals(*seed, *pairs, start, *days, func(r sim.SignalRow) error {
		n++
		// tag, time_tag, value, value_json, time_tag_at_source, flags (0x20 analog)
		_, err := fmt.Fprintf(w, "%s,%s,%g,,%s,00100000\n", r.Tag, r.Time.Format(pgTime), r.Value, r.Source.Format(pgTime))
		return err
	})
	if err = errors.Join(err, w.Flush(), f.Close()); err != nil {
		return err
	}
	rows := make([]any, len(ans))
	for i, a := range ans {
		rows[i] = a
	}
	if err := writeLines(filepath.Join(*out, "answers.jsonl"), rows); err != nil {
		return err
	}
	fmt.Printf("%s: %d rows, %d signals, %d days\n", *out, n, 2**pairs, *days)
	return nil
}
