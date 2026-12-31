# DOX: src/ftp-sftp-go — FTP/FTPS/SFTP File Transfer Driver (Go)

## Purpose

Go client (`protocolDriver: "FTP_SFTP"`) that moves files of devices over SFTP, FTPS or FTP.
It has no tags and no commands.

## Ownership

- ftp-sftp-go owns the driver, its tests and its `README.md` (the operator reference)

## Local Contracts

- **Language:** Go 1.26, module `ftp-sftp-go`, `cmd/` + `internal/` layout, listed in `src/go.work`
- **Libraries:** `github.com/pkg/sftp` with `golang.org/x/crypto/ssh`, and `github.com/jlaffaye/ftp`
- **Names:** binary `ftp-sftp-client(.exe)`, Supervisor program `ftpsftpclient`, Windows service
  `JSON_SCADA_ftpsftpclient`, process-manager key `FTP_SFTP`
- **File operations** (requests, scans, storage, retries) belong to `go-common/jsfiles`. This module
  only implements `jsfiles.Remote` (`session.go`, `sftp.go`, `ftp.go`)
- **Server identity** is never optional: no credentials before the SFTP host key matches, and no
  setting that accepts any TLS certificate
- **Paths** stay inside the configured folders: `steps` checks every level, and symbolic links are
  neither listed nor followed. `RealPath` of an SFTP server does not resolve links, do not rely on it
- **Plain FTP** and `legacyAlgorithms` are opt-in and logged
- **Cancellation** covers every step that waits on the device: connecting, the session checks
  and the operation itself

## Verification

- `go vet ./...` and `go test -race ./...` (in-process SFTP, FTP and FTPS servers)

## Child DOX Index

None.
