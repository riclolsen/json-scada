// ftp_sftp_client retrieves, sends and deletes files of devices that offer
// SFTP, FTPS or FTP (protocol driver FTP_SFTP).
//
// {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
// Licensed under the GNU General Public License v3. See LICENSE in the repo root.
package main

import (
	"os"

	"ftp-sftp-go/internal/clientapp"
)

func main() { os.Exit(clientapp.Main(os.Args)) }
