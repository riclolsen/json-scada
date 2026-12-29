/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Command s7client is the {json:scada} Siemens S7 client driver.
// Usage: s7-client [instance] [logLevel] [configFile]
package main

import (
	"os"

	"s7-go/internal/clientapp"
)

func main() { os.Exit(clientapp.Main(os.Args)) }
