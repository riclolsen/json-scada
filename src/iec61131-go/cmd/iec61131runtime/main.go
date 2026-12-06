/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Command iec61131runtime is the {json:scada} IEC 61131-3 soft-PLC driver.
//
// Usage:
//
//	iec61131-runtime [instance] [logLevel] [configFile]     run the driver
//	iec61131-runtime check  (--dir D | --project P [--working] | --stdin) [--json] [--config F]
//	iec61131-runtime pull   --project P --dir D [--deployed] [--config F]
//	iec61131-runtime push   --dir D [--project P] [--deploy] [--comment C] [--user U] [--config F]
//	iec61131-runtime deploy --project P [--comment C] [--user U] [--config F]
//	iec61131-runtime version
package main

import (
	"os"

	"iec61131-go/internal/app"
	"iec61131-go/internal/cli"
)

func main() {
	if len(os.Args) > 1 {
		if code, ok := cli.Dispatch(os.Args[1], os.Args[2:], os.Stdin, os.Stdout, os.Stderr); ok {
			os.Exit(code)
		}
	}
	os.Exit(app.Run(os.Args[1:]))
}
