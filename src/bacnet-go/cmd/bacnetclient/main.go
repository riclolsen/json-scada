/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Command bacnetclient is the {json:scada} BACnet/IP client driver.
// Usage: bacnet-client [instance] [logLevel] [configFile]
package main

import (
	"os"

	"bacnet-go/internal/clientapp"
)

func main() { os.Exit(clientapp.Main(os.Args)) }
