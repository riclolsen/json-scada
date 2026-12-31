# FTP / FTPS / SFTP client driver

Lists, retrieves, deletes and sends files of devices and servers over SFTP, FTPS or plain FTP (`protocolDriver: "FTP_SFTP"`). It has no tags and no commands. Files are used from the Files page of the Admin UI and stored in MongoDB (see [File transfer](../../docs/schema.md#file-transfer)).

## Running

```
ftp-sftp-client <instance> <logLevel> <configFile>
```

The defaults are instance `1`, log level `1` and `../conf/json-scada.json`. The service is `ftpsftpclient` (Supervisor) or `JSON_SCADA_ftpsftpclient` (Windows), started by the administrator. The driver reads its connections when it starts: restart it after changing them.

## Connection

Create the connection in the Admin UI, driver `FTP_SFTP`, and enable file transfer on it.

| Field | Meaning |
|-------|---------|
| `ipAddresses` | `host` or `host:port`, tried in order. Default ports: 22 (SFTP), 21 (FTP and explicit FTPS), 990 (implicit FTPS) |
| `username`, `password` | Sign-in. FTP without a user name signs in as `anonymous` |
| `privateKeyFilePath` | SSH sign-in key (SFTP), or the key of the TLS client certificate |
| `privateKeyPassphrase` | Passphrase of the SSH key. The key of a TLS client certificate must not have one |
| `rootCertFilePath` | FTPS: authority of the server certificate; the file may hold several. Without it, those of the system |
| `peerCertFilePath`, `peerCertFilesPaths` | FTPS: when given, only these server certificates are accepted |
| `localCertFilePath` | FTPS: client certificate, when the server asks for one |
| `chainValidation` | FTPS: also validate the chain of a given server certificate |
| `fileTransfer.protocol` | `sftp` (default), `ftps` (explicit TLS), `ftps-implicit` or `ftp` |
| `fileTransfer.hostKeyFingerprint` | SFTP: `SHA256:...` of the server host key, required |
| `fileTransfer.timeZone` | Zone of the listing times, such as `America/Sao_Paulo`. Default UTC |
| `fileTransfer.recursive` | Also look into subfolders |
| `fileTransfer.legacyAlgorithms` | Accept weak SSH algorithms, or TLS 1.0 and 1.1 |

The other `fileTransfer` settings (folders, patterns, automatic retrieval, rights of deleting and sending) are the same for all drivers.

### Host key of an SFTP server

No credentials are sent until the fingerprint of the server is accepted. Leave it empty, run _Test_ on the Files page, compare the fingerprint in the error with the one of the server (`ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` there) and put it in the connection.

## Behaviour

* Only the configured folders are used. Symbolic links are not listed or followed. FTP has no call to check a link, so this relies on what the listing of the server shows.
* Files are sent under a temporary name (`.jstmp`) and renamed, so a partial file never takes the final name.
* FTP listings without precise times are completed with `MDTM` when the server has it. Otherwise no time is given.
* A connection is opened when needed, closed after 30 s without use and abandoned after 60 s without progress. An open connection that does not answer a check within 10 s is replaced. A cancelled operation gives up at once, also while the connection is being checked or opened.
* There is no option to accept any server certificate or host key.
* Plain FTP sends the password and the files unencrypted.

## Security events

`sftp.hostkey.changed`, `sftp.hostkey.unknown`, `tls.certificate.rejected` and `auth.failed`, at most one of each kind every 10 minutes for each server.

## Build and test

```
go build -o ../../bin/ftp-sftp-client ./cmd/ftpsftpclient
go test -race ./...
```
