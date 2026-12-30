# Beckhoff ADS client driver

Client of TwinCAT PLCs over ADS (`protocolDriver` `ADS`), in Go, on
[go-ads](https://github.com/otfabric/go-ads).

**State: not tried on TwinCAT.** It reads variables by polling and writes commands. It uses no
notifications, creates no tags, has no Secure ADS and raises no security events. It is not
yet part of the installers, Docker images, process manager or Admin UI: start it by hand. It was
tested against other ADS implementations (see [Testing](#testing)), never against a TwinCAT runtime
or a Beckhoff device.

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
| `ipAddresses` | required | Address of the AMS router, `host[:port]`, port 48898. More than one are tried in turn |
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
| `useSecurity` | `false` | Secure ADS is not implemented: with `true` the connection is not started |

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

The driver creates no tags.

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
`NaN` and infinity make the value invalid. Reads carry no time of the PLC.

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

Commands raise no security events yet. Anyone who can write `commandsQueue` can write to any writable
variable of the PLCs of an enabled connection.

## Behaviour

- Variables are read by handle, up to 500 and 64 KB in a request. A handle of a program that changed
  is opened again. Changes of the program are not otherwise watched, and in STOP the values are
  published as read.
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
`tagsRefused`), `tags`, `tagsRefused`, `refusedReasons` (the first 20), `sessions`, `reads`,
`errors`, `timeouts`, `giCount`, `pollMs`, `pollOverruns`, `singleRequests` (one request for each
variable), `commandsOk`, `commandsFailed`, `lastError`.

## Troubleshooting

| `lastError` | Action |
|---|---|
| `connection refused` | TwinCAT not running, or port 48898 closed |
| `no answer from the AMS router: add a route` | Add the route with the NetID and address shown |
| `NetID ... is not known by the router` | Correct `amsNetId` |
| `no runtime at AMS port` | Correct the common address or `amsPort` |
| `sessions keep ending` | Another ADS program on the host uses the same PLC |
| `the types of the PLC cannot be read` | Structures and arrays are not read, enumerations are numbers |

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

None of these servers has the grouped opening of variables that TwinCAT documents, so that path is
tested only against the library's own simulator.
