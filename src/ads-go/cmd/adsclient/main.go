/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Command adsclient is the {json:scada} Beckhoff ADS client driver.
// Usage: ads-client [instance] [logLevel] [configFile]
package main

import (
	"os"

	"ads-go/internal/clientapp"
)

func main() { os.Exit(clientapp.Main(os.Args)) }
