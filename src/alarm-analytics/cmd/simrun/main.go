// Command simrun runs the simulated scenarios of the alarm analytics and
// scores the results against their answers. Development tool: it is not
// installed. See ../../README.md.
package main

import (
	"fmt"
	"os"
	"sort"
)

var commands = map[string]struct {
	about string
	run   func(args []string) error
}{
	"list":    {"list the scenarios", runList},
	"health":  {"score the detectors of the sensor health in memory", runHealth},
	"signals": {"write long analog histories with sensor faults, for PostgreSQL (see tools/load-signals.js)", runSignals},
	"drift":   {"find drifting meters in the residual reports of src/cim-ems/tools/drift_history.py", runDrift},
	"check":   {"compare what the real chain wrote with the memory model (see tools/run-chain.js)", runCheck},
	"score":   {"run scenarios in memory and print the score report", runScore},
	"report":  {"run every scenario and compare the scores with the targets", runReport},
	"chatter": {"run the chatter scenarios in memory and print the score report", runChatter},
	"show":    {"show one run of a trip scenario: the truth and the incidents found", runShow},
	"export":  {"write a scenario as files, with the alarms and hist rows the memory model expects", runExport},
	"tune":    {"search better correlator weights, on the demo site and without the scenarios kept aside", runTune},
}

func main() {
	if len(os.Args) < 2 || commands[os.Args[1]].run == nil {
		usage()
		os.Exit(2)
	}
	if err := commands[os.Args[1]].run(os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "simrun:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: simrun <command> [options]")
	names := make([]string, 0, len(commands))
	for n := range commands {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(os.Stderr, "  %-10s %s\n", n, commands[n].about)
	}
	fmt.Fprintln(os.Stderr, "run 'simrun <command> -h' for the options of a command")
}
