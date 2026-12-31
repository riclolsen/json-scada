# Beckhoff ADS client driver

Client of TwinCAT PLCs over ADS (`protocolDriver` `ADS`), in Go, on
[go-ads](https://github.com/otfabric/go-ads).

**State: experimental, not tried on TwinCAT.** It was tested against other ADS implementations (see
[Testing](#testing)), never against a TwinCAT runtime or a Beckhoff device. That is why
notifications are off unless `useNotifications` is set, and Secure ADS is experimental.

## Build and run

```sh
go build -o ../../bin/ads-client ./cmd/adsclient
../../bin/ads-client [instance] [logLevel] [configFile]
```

The arguments are also the environment variables `JS_ADS_INSTANCE`, `JS_ADS_LOGLEVEL`,
`JS_ADS_CONFIG_FILE` (or `JS_CONFIG_FILE`). On Windows: `build.bat`.

## Prepare the PLC

1. Add a route on the PLC (TwinCAT system manager, or the TwinCAT icon: Router, Edit Routes) for the
   driver: its AMS NetID and the IP address of its host. Unless `localAmsNetId` is set, the NetID is
   that IP address followed by `.1.1` (`192.168.0.50.1.1`). Each node of a redundant pair needs its
   own route.
2. Allow TCP port 48898 (and UDP port 48899 when `amsNetId` is left empty) in the firewall of the PLC.

The driver never adds a route: that would send the password of the PLC in clear text.

**One connection per PLC.** An AMS router keeps one TCP connection for each remote IP address, so a
second ADS program on the driver's host (another driver instance, PLC4X, a TwinCAT installation)
breaks it, and the other way round. Put all runtimes of a PLC into one connection and tell them
apart with the common address of the tags. A second connection of the instance with the same address
is not started.

## Connection settings (`protocolConnections`)

| Key | Default | Meaning |
|---|---|---|
| `protocolDriver` | `ADS` | |
| `protocolDriverInstanceNumber`, `protocolConnectionNumber`, `name`, `enabled` | | As in other drivers |
| `ipAddresses` | required | Address of the AMS router, `host[:port]`, port 48898, or 8016 with `useSecurity`. More than one are tried in turn |
| `ipAddressLocalBind` | empty | Local address of the TCP connection |
| `amsNetId` | empty | NetID of the PLC. Empty: asked on UDP port 48899 |
| `amsPort` | `851` | Runtime of the tags without a common address: 851, 852... (TwinCAT 3), 801, 811... (TwinCAT 2) |
| `localAmsNetId` | empty | Our NetID, as in the route of the PLC. Empty: local IP address plus `.1.1` |
| `localAmsPort` | `33000` | Our AMS port |
| `timeoutMs` | `3000` | Request timeout, 100 to 60000 |
| `pollingInterval` | `1000` | Milliseconds between polls, 50 to 86400000 |
| `giInterval` | `300` | Seconds between integrity reads, 5 to 86400 |
| `useSumCommands` | `true` | Read many variables with one request, changing by itself to one request for each variable when the device has no sum commands. `false`: never ask for many |
| `commandsEnabled` | `false` | Let commands write to the PLC, see [Commands](#commands) |
| `useNotifications` | `false` | Subscribe variables, see [Notifications](#notifications) |
| `notificationCycle` | `100` | Milliseconds between the PLC's checks for a change, 10 to 60000 |
| `notificationMaxDelay` | `0` | Milliseconds that the PLC may collect changes before sending, 0 to 10000 |
| `maxNotifications` | `500` | Subscriptions of a runtime, 0 to 1000; the other variables are polled |
| `autoCreateTags` | `false` | Create tags from the symbol table, see [Automatic tags](#automatic-tags) |
| `autoCreateCommandTags` | `false` | Also a command tag for each variable that can be written |
| `topics` | `[]` | Symbol filters of the automatic tags; empty takes all |
| `peerIdentification` | `true` | Ask the PLC who it is, see [Security](#security) |
| `useSecurity` | `false` | Secure ADS, see [Secure ADS](#secure-ads-experimental) |
| `localCertFilePath`, `privateKeyFilePath` | empty | Our certificate and key (PEM), required with `useSecurity` |
| `peerCertFilesPaths` | `[]` | Accepted certificates of the router, compared by SHA-256 fingerprint |
| `rootCertFilePath` | empty | CA of the router's certificate, instead of `peerCertFilesPaths` |

```json
{
  "protocolDriver": "ADS",
  "protocolDriverInstanceNumber": 1,
  "protocolConnectionNumber": 3801,
  "name": "ADSDEMO",
  "enabled": true,
  "commandsEnabled": false,
  "ipAddresses": ["192.168.0.10"],
  "amsNetId": "192.168.0.10.1.1",
  "amsPort": 851,
  "pollingInterval": 1000,
  "giInterval": 300
}
```

The instance setting `keepProtocolRunningWhileInactive` keeps the standby node connected.

## Tags

| Field | Meaning | Examples |
|---|---|---|
| `protocolSourceConnectionNumber` | Connection | `3801` |
| `protocolSourceCommonAddress` | AMS port of the runtime; empty or `0`: `amsPort` | `852` |
| `protocolSourceObjectAddress` | Name of a variable (not case sensitive), or a direct address | `MAIN.fbTank.fLevel`, `GVL.aTemp[3]`, `%MW10`, `16#4020:100` |
| `protocolSourceASDU` | Type. For a variable it may be empty; if given, it must be the type in the PLC (or the type under an alias). Required for a direct address | `REAL`, `STRING(80)` |

Prefer variable names. A direct address does not follow a change of the program, so after one it can
read another variable.

## Automatic tags

With `autoCreateTags`, the active node creates a supervised tag for each elementary variable and
member of the symbol table: at the first session, and again when the program changes.

- `topics` select by path, on whole segments and without case: `MAIN.fbTank` takes everything under
  it, `GVL.*.fValue` one level in between, `MAIN.aTemp[3]` one element.
- Skipped: pointers, references, interfaces, `TwinCAT_SystemInfoVarList`, `Constants`, and arrays of
  more than 100 elements unless a filter names them.
- A connection gets at most 20000 tags. At the limit `lastError` says so and the log counts the
  variables left out by first name, to help choose filters.
- Tag `<connection>.<variable>` (`~2`, `~3`... when taken), `group1` the connection, `group2` the first
  name (`MAIN`, `GVL`), `group3` the parent. The description is the comment in the PLC.
- `autoCreateCommandTags` adds `<tag>;cmd`. A PLC reports most variables as writable: **use filters**,
  or every one of them gets a command tag.
- A tag that exists is left alone and no tag is ever removed. One whose variable is gone is invalid.

## Values

| PLC type | `valueAtSource` | `valueStringAtSource` |
|---|---|---|
| `BOOL` | 0 or 1 | `true`, `false` |
| Integers, `BYTE`, `WORD`, `DWORD`, `LWORD` | number (exact to 2^53) | all digits |
| `REAL`, `LREAL` | number | number |
| Enumeration | number | name |
| `STRING`, `WSTRING` | the number in the text, or 0 | text |
| `TIME`, `LTIME`, `TOD`, `LTOD` | milliseconds | duration, or time of day |
| `DATE`, `DT`, `LDATE`, `LDT` | milliseconds since 1970, the PLC clock taken as UTC | ISO 8601 |
| Structure, array | 0 | JSON, also in `valueJsonAtSource` |

Pointers, references, variables over 64 KB and JSON over 64 KB are refused: select members.
`NaN` and infinity make the value invalid. Reads carry no time of the PLC; notifications do.

## Commands

Off unless `commandsEnabled` is true. A command tag (`origin` `command`) has the same address fields
as a supervised one; `protocolSourceASDU` is a check for a variable and required for a direct address.

- The number sent is (value - `kconv2`) / `kconv1` of the command tag; for a `BOOL` it is 0 or 1,
  and `kconv1` `-1` inverts it. `STRING` and `WSTRING` take `valueString`. Integers are rounded,
  times are in milliseconds, dates in milliseconds since 1970, an enumeration takes only its values.
- A command is sent by the active node, within 10 s of its creation, to a runtime in state Run. It is
  written **once** and never repeated.
- Not written: read-only variables, pointers, references, structures and arrays (command their
  members), values that do not fit, inputs and outputs (`%I`, `%Q`), and index groups from `0xF000`.
- The variable is read back after 100 ms into its supervised tags.

| `resultDescription` | Meaning |
|---|---|
| `OK` | Accepted |
| `OK - the PLC has another value now` | Accepted; the program changed the value at once |
| `refused by the PLC` | The PLC answered with an error |
| `no confirmation from the PLC` | No answer: the command **may have been executed**, check before sending it again |
| `not sent` or another text | The driver did not write; the text says why |

Anyone who can write `commandsQueue` can write to any writable variable of the PLCs of an enabled
connection.

## Notifications

With `useNotifications` the PLC sends a variable when it changes, so short changes are seen and
values carry the PLC's time (`timeTagAtSource`, taken when it is within 10 s of the driver's clock;
the first sample after subscribing has none). Structures, arrays, values over 1 KB, direct addresses
and what is over `maxNotifications` are polled, in the order of the tags' `_id`. A refused
subscription is polled and asked for again after 10 minutes. All variables are read at each integrity
read, so keep `giInterval` below the tags' `invalidDetectTimeout`.

## Behaviour

- Variables are read by handle, up to 500 and 64 KB in a request.
- The state of each runtime is asked every 10 s, and subscribed with `useNotifications`. Out of Run
  its tags are invalid and not topical, and it takes no commands. A device that leaves this
  subscription, or the question for its symbol version, unanswered is connected again without it.
- The revision of the program is checked every 10 s. After a download or an online change all handles
  and subscriptions are opened again, so that a tag never gets the value of another variable.
  **TwinCAT 2 has no way to tell an online change**; only a handle that the PLC refuses shows it.
- Values are written to `realtimeData` when they change (cause 3) and all of them at each integrity
  read (cause 20). Without a session the tags are invalid.
- A variable that cannot be read is invalid and spoils no other; it is tried again with each integrity
  read. An AMS port without a runtime does not end the session: its tags are invalid, and it is asked again
  every 30 s, or at the integrity read when that is sooner. The connection is connected while one of
  the runtimes of its tags answers.
- A variable whose name cannot be sent (a zero byte, or characters that the code page of the PLC
  does not have) is invalid and counted in `tagsRefused`. A direct address whose type takes more than
  64 KB is skipped, with a line in the log.
- A device that refuses a grouped request (codes 0x700, 0x701, 0x702), or has never answered one and
  stays silent, is asked one variable at a time: the driver opens the session again, once, and keeps
  this for the endpoint until it restarts. Polls then take one round trip per variable.
- A lost session is opened again after 1 s, doubling up to 30 s.
- Alarm chatter control (`pointSuppressions`) applies as in the other drivers.

## Statistics (`protocolConnections.stats`)

`status`, `endpoint`, `amsNetId`, `localAmsNetId`, `runtimes` (per AMS port: `state`, `tags`,
`tagsRefused`, `subscribed`, `polled`, `revision`, `revisionSupported`), `samples` (notifications
taken), `samplesLost`, `programChanges`, `peerIdentity`, `tags`, `tagsRefused`, `refusedReasons` (the first 20), `sessions`, `reads`,
`errors`, `timeouts`, `giCount`, `pollMs`, `pollOverruns`, `singleRequests` (one request for each
variable), `commandsOk`, `commandsFailed`, `lastError`.

## Security

Events go to `secEvents` with `protocol` `ads`: `peer.identified`, `peer.identity_changed`,
`peer.mac_changed`, `tls.cert_changed`, `tls.cert_rejected`, `remote.state`,
`remote.program_changed` (download or online change), `access.object_nonexistent`,
`access.read_denied`, `cmd.rejected`, `cmd.object_unknown`, `cmd.unnecessary`, `cmd.stale_time`,
`flood.controls` and `proto.bad_response`. See [the schema](../../docs/schema.md).

`stats.peerIdentity` has what the PLC says of itself. The computer's name and versions come from
UDP port 48899, which is not authenticated: they are a claim. Plain ADS has no encryption and no
authentication; keep it on a protected network.

## Secure ADS (experimental)

ADS in TLS on port 8016, not tried with a TwinCAT router. The router has to trust the certificate of
`localCertFilePath`, and the driver trusts the router's by its fingerprint
(`peerCertFilesPaths`) or by its CA (`rootCertFilePath`, with the router's address as the name in the
certificate). There is no fallback to plain ADS.

TwinCAT 3.1 with default settings offers TLS 1.2 cipher suites that Go does not have. Set TLS 1.3 in
`StaticRoutes.xml` of the router:

```xml
<RemoteConnections><Server><Tls><Version>tlsv1.3</Version></Tls></Server></RemoteConnections>
```

## Troubleshooting

| `lastError` | Action |
|---|---|
| `connection refused` | TwinCAT not running, or port 48898 closed |
| `no answer from the AMS router: add a route` | Add the route with the NetID and address shown |
| `NetID ... is not known by the router` | Correct `amsNetId` |
| `no runtime at AMS port` | Correct the common address or `amsPort` |
| `sessions keep ending` | Another ADS program on the host uses the same PLC |
| `the types of the PLC cannot be read` | Structures and arrays are not read, enumerations are numbers |
| `the certificate is not trusted` | Correct `peerCertFilesPaths` or `rootCertFilePath` |
| `no version or cipher suite in common` | Set TLS 1.3 on the router |
| `subscriptions refused` | Lower `maxNotifications`; the variables are polled meanwhile |
| `no more automatic tags` | Select variables with `topics` |

Log level 3 traces the requests; values are never logged by the library.

## Testing

```sh
go test -race ./...   # against the simulated PLC of go-ads
./interop.sh          # against other ADS implementations, needs Docker
```

`interop.sh` runs the driver against the servers of the
[OT Fabric interoperability suite](https://github.com/otfabric/ads-interop), v0.14.0:

| Server | Variables by name | Direct addresses | Grouped requests |
|---|---|---|---|
| Beckhoff .NET packages | all types of the fixtures | yes | none: changes to single requests |
| ads-async | elementary types; it gives no types | yes | direct addresses only |
| pyads | no: its symbol entries are malformed | yes | direct addresses only |
| ads-rs | no: it has no symbols by name | yes | none: changes to single requests |

The suite also sends commands by name, and by address to the servers that take writes by address
(not ads-async).

The suite runs with `useNotifications`. None of its servers delivers samples that the driver can use
(the Beckhoff .NET one sends more bytes than asked, which the library rejects), so the variables stay
polled: **the delivery of notifications is tested only against the library's own simulator.** A
variable is polled until its first sample arrives, so such a device gives no stale values.

None of these servers has the grouped opening of variables that TwinCAT documents, so that path is
tested only against the library's own simulator.
