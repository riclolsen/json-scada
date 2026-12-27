# Siemens S7 Client Driver (Go)

Polls the memory of Siemens S7 PLCs (S7-300, S7-400, S7-1200, S7-1500, WinAC, LOGO! and
compatible controllers) over S7comm on ISO-on-TCP, and writes the commands from `commandsQueue`
to them. It registers as protocol driver **`S7`**.

The binary is `bin/s7-client` (`bin\s7-client.exe` on Windows); the service is `s7client` under
Supervisor and `JSON_SCADA_s7client` on Windows. The protocol is
[go-s7comm](https://github.com/otfabric/go-s7comm).

Supported: inputs, outputs, markers, data blocks, timers and counters, by absolute address. Not
supported: S7comm-plus and what needs it (symbolic names, data blocks with optimized access,
passwords, TLS), alarms and other messages the PLC sends by itself, reading the clock, program
upload or download, and serving {json:scada} data to PLCs. The protocol gives no list of
variables, so the driver creates no tags: they are configured by hand or imported.

## Preparing the PLC

- **S7-300, S7-400:** nothing to prepare, unless the CPU has a protection level.
- **S7-1200, S7-1500:** in TIA Portal,
  - permit access with PUT/GET communication from remote partners (CPU properties, *Protection &
    Security*, *Connection mechanisms*). It is off by default, and the driver then shows
    `enable PUT/GET access` in `lastError`;
  - set an access level that allows reading, and writing for commands, without a password;
  - clear *Optimized block access* in the attributes of the data blocks to be read, and compile
    and download them. The offsets that addresses need are only shown then.
- **LOGO!, S7-200 (CP 243-1):** configure an S7 connection in the device and set `localTsap` and
  `remoteTsap` to its TSAPs.

PUT/GET access has no authentication: see [Security events](#security-events).

## Running

```
s7-client [instance] [logLevel] [configFile]
```

| Argument | Default | Environment override |
|---|---|---|
| instance number | `1` | `JS_S7_INSTANCE` |
| log level, 0 to 3 | `1` | `JS_S7_LOGLEVEL` |
| config file | the first that exists of `../conf/json-scada.json`, `../../conf/json-scada.json`, `c:/json-scada/conf/json-scada.json` | `JS_S7_CONFIG_FILE`, then `JS_CONFIG_FILE` |

At startup the driver creates the `protocolDriverInstances` document for `S7` when there is none,
exits when the instance is disabled, and loads the enabled `protocolConnections` with
`protocolDriver: "S7"` and its instance number (it exits when there are none).

Build it with `go build -ldflags="-s -w" -o ../../bin/s7-client ./cmd/s7client`, or `build.bat` on
Windows.

## Connection configuration (`protocolConnections`)

One connection is one PLC.

```js
db.protocolConnections.insertOne({
  protocolDriver: 'S7',
  protocolDriverInstanceNumber: 1.0,
  protocolConnectionNumber: 3501.0,    // unique across the whole system
  name: 'PLC1',
  description: 'Boiler PLC',
  enabled: true,
  commandsEnabled: false,              // true lets the driver write to the PLC

  ipAddresses: ['192.168.0.10'],
  rack: 0.0,
  slot: 1.0,                           // 2 for S7-300
  localTsap: '',
  remoteTsap: '',
  ipAddressLocalBind: '',

  timeoutMs: 3000.0,
  pollingInterval: 1000.0,
  giInterval: 300.0,
  maxAddressGap: 8.0,
  maxPduSize: 480.0,

  peerIdentification: true,
  stats: null
})
```

Every key is optional except `protocolDriver`, `protocolDriverInstanceNumber`,
`protocolConnectionNumber`, `enabled` and `ipAddresses`. A missing key, `null` or a value of the
wrong type takes the default; numbers outside the range are moved to its nearest end.

| Key | Default | Meaning |
|---|---|---|
| `protocolConnectionNumber` | | Number of the connection, unique across the whole system. |
| `name` | `S7-<number>` | Name of the connection, used in the log. |
| `commandsEnabled` | `false` | With `false` commands are ignored and the driver cannot write to the PLC. A new connection is saved with `false`, whatever it is sent: enable commands in a later save. |
| `ipAddresses` | | Address of the PLC, `ip[:port]` (port 102 by default). More than one are other ways to the same PLC, or its redundant partner: see [Sessions](#sessions). |
| `rack` | `0` | Rack of the CPU, 0 to 7. |
| `slot` | `1` | Slot of the CPU, 0 to 31: 2 for an S7-300; 1 (or 0) for an S7-1200 or S7-1500; as in the hardware configuration for an S7-400 or WinAC. |
| `localTsap` | `""` | TSAP of the driver, two hexadecimal octets as in `10.00`. Empty is `01.00`. |
| `remoteTsap` | `""` | TSAP of the PLC, as in `03.02`. Empty makes it of `rack` and `slot`; when set these are not used. |
| `ipAddressLocalBind` | `""` | Local IP address to connect from. Empty leaves it to the system. |
| `timeoutMs` | `3000` | Time to connect, and to wait for each answer, 100 to 60000. |
| `pollingInterval` | `1000` | Period of the reads in milliseconds, at least 50. |
| `giInterval` | `300` | Period, in seconds, of the integrity cycle (every value published, refused tags tried again), 5 to 86400. |
| `maxAddressGap` | `8` | Unused bytes that a read may take to join two tags, 0 to 400. |
| `maxPduSize` | `480` | Size of the PDU asked for, 240 to 960. The PLC may grant less. |
| `peerIdentification` | `true` | Read the identity and the operating mode of the CPU, see [Peer identification](#peer-identification). |
| `stats` | | Written by the driver, see [Statistics](#statistics). The identity stored there is compared with the current one at start. |

To keep acquiring data on a redundant node that is not the active one, set
`keepProtocolRunningWhileInactive` in the `protocolDriverInstances` document of the driver (read at
start).

Without a valid address, or with an invalid TSAP, the connection is not started, and its `status`
is `configuration error`.

## Tag addressing (`realtimeData`)

| Field | Value |
|---|---|
| `protocolSourceConnectionNumber` | The connection's `protocolConnectionNumber`. |
| `protocolSourceCommonAddress` | Not used. |
| `protocolSourceObjectAddress` | The absolute address, see below. |
| `protocolSourceASDU` | The data type, see [Data types](#data-types). |

Addresses are written as in STEP 7 and TIA Portal, with or without the leading `%`, in upper or
lower case:

| Address | Meaning |
|---|---|
| `DB1.DBX10.3` | Bit 3 of byte 10 of data block 1. |
| `DB1.DBB10`, `DB1.DBW10`, `DB1.DBD10`, `DB1.DBL10` | Byte, word (2 bytes), double word (4) and long word (8) at byte 10. |
| `M10.2`, `MB10`, `MW10`, `MD10` | Markers. |
| `I0.0`, `IB0`, `IW0`, `ID0` | Inputs (process image), also with the German letter `E`. |
| `Q0.0`, `QB0`, `QW0`, `QD0` | Outputs (process image), also with the German letter `A`. |
| `T5`, `C5` | S5 timer 5 and counter 5 of an S7-300 or S7-400, by number; `Z5` is also counter 5. |

Peripheral addresses (`PIW256`) cannot be read: use the process image.

## Data types

`protocolSourceASDU` is the type of the variable. A `W`, `D` or `L` address must have the size of
the type. A `B` address, or bit 0 (`DB1.DBX10.0`), takes any type but `bool`, and is how text and
date variables are addressed.

| `protocolSourceASDU` | Also | Value |
|---|---|---|
| `bool` | `boolean`, `bit`, `digital` | 0 or 1. Needs a bit address. |
| `byte` | `usint`, `uint8` | 0 to 255. |
| `sint` | `int8` | -128 to 127. |
| `word` | `uint`, `uint16` | 0 to 65535. |
| `int` | `int16` | -32768 to 32767. |
| `dword` | `udint`, `uint32` | 0 to 4294967295. |
| `dint` | `int32` | -2147483648 to 2147483647. |
| `lword`, `lint` | `ulint`, `uint64`, `int64` | 64 bits. The number is rounded above 2^53; `sourceDataUpdate.valueStringAtSource` has every digit. |
| `real` | `float`, `float32` | 32-bit floating point, in its shortest decimal form (21.3, not 21.299999237). `NaN` is invalid. |
| `lreal` | `double`, `float64` | 64-bit floating point. |
| `bcd16`, `bcd32` | | 3 or 7 decimal digits and sign. |
| `s5time` | | Milliseconds. |
| `time` | | Milliseconds. |
| `ltime` | | Nanoseconds. |
| `counter` | | S5 counter, 0 to 999. |
| `char[n]` | | Text of `n` characters, one without `[n]`. |
| `string[n]` | | STRING of `n` characters, 254 without `[n]`. |
| `wstring[n]` | | WSTRING of `n` characters, 254 without `[n]`. |
| `date` | | DATE. |
| `tod` | `time_of_day` | Milliseconds since midnight. |
| `dt` | `date_and_time` | DATE_AND_TIME. |
| `ldt` | | LDT. |
| `dtl` | | DTL. |

Without a type an `X` address is a `bool`, `B` a `byte`, `W` a `word`, `D` a `dword`, `L` an
`lword`, `T` an `s5time` and `C` a `counter`. A `real`, or a signed number, must be declared: the
address does not tell it.

- Give `string` and `wstring` the length declared in the PLC. A longer one may go past the end of
  the data block, which the PLC refuses.
- Texts are published in `valueString`, and also as a number when they are one.
- Dates are milliseconds since 1970, with the text (`2026-12-27T13:14:15.678`) in
  `sourceDataUpdate.valueStringAtSource`. The PLC does not tell its time zone: the date is taken
  as UTC.
- A content the type does not allow (a digit over 9 in BCD, an impossible date, a string longer
  than its maximum) is invalid.
- The driver does not apply `kconv1`/`kconv2` to supervised tags; the data processor does.

A tag with an address or type that cannot be used is left out, with a line in the log (level 2).

A supervised tag:

```json
{
  "protocolSourceConnectionNumber": 3501,
  "protocolSourceObjectAddress": "DB1.DBD4",
  "protocolSourceASDU": "real"
}
```

## Reading

Every `pollingInterval` the driver reads all the tags and publishes the values that changed.
Tags of the same area and data block with up to `maxAddressGap` unused bytes between them are read
together, and as many reads as fit the PDU go in one request, at most 20. Variables read often are
best kept close together in few data blocks. S7comm has no spontaneous data: a change shorter
than the interval is not seen.

- When the PLC refuses a read of several tags, each is read on its own, so that only the ones to
  blame are invalid. They are counted in `tagsRefused`, reported once, and tried again on every
  integrity cycle, so a data block loaded later is found.
- An integrity cycle runs when a session starts, when the tags change and every `giInterval`
  seconds.
- The time tag is the driver's: the values have none in the PLC.

A value that cannot be read keeps the last one and is marked invalid. The cause of transmission is
20 for integrity cycles and 3 for changes. New and changed tags are found within a minute.

## Sessions

The driver connects to the first of `ipAddresses`. After a failure to connect it tries the next
one at once, and all of them again after 1 second, doubling to 30. A session that was working and
is lost is first tried again at the same address. Meanwhile the tags are marked invalid.

A CPU serves few connections, 8 to 32 for most: other clients (panels, other SCADA systems) use
them too. Each connection of the driver takes one.

## Commands

A `commandsQueue` document for the connection is written when the node is active and the PLC is
connected. Commands run one at a time in arrival order, between the reads. Expiry (10 seconds),
the active node and the session are checked again just before the write.

A command is executed at most once. Before anything else the driver marks it `delivered` in one
atomic update, and leaves a command already delivered, acknowledged or cancelled alone, so a node
that replays it after a failover does not write it again. A command whose driver stops between that
update and the acknowledgement stays without an outcome: check the PLC before sending it again.

- The address and the types are the same as in supervised tags. Dates (`date`, `tod`, `dt`, `ldt`,
  `dtl`), timers and counters are read-only.
- A `bool` takes 0 or 1 and changes only its bit.
- For numbers the driver writes (value - `kconv2`) / `kconv1`, with the factors of the command
  tag, so that a command is in the same units as the supervised value; `kconv1` = -1 inverts a
  `bool`. Integers are rounded. A value outside the range of the type is refused.
- `char`, `string` and `wstring` write the text of `valueString`. A `string` longer than the
  maximum length it has in the PLC is refused, and that maximum is not changed.
- A value takes one write request: at most the PDU size less 28 bytes (212 bytes with a PDU of 240,
  452 with 480). A longer one is refused and nothing is written.
- Inputs can be written, but the PLC overwrites them with the state of the terminals.

After the write the tags on the same bytes are read back and published at once. A write is sent
once: with no answer, the command may or may not have been executed.

The command is acknowledged `OK`, or with the failure: `refused by the PLC: <reason>`,
`no connection to the PLC`, `command expired`, `this node is no longer the active one`,
`no confirmation from the PLC, the command may have been executed`, or the reason the address or
value was refused.

## Statistics

| Field | Meaning |
|---|---|
| `status` | `connecting`, `connected`, `disconnected`, `stopped` or `configuration error`. `stats.isConnected` is `true` while connected: a session is open and the PLC answers. |
| `address` | Address of the PLC in use, or being tried. |
| `pduSize` | PDU size the PLC granted. |
| `cpuState` | Operating mode of the CPU, `RUN`, `STOP`, `STARTUP` or `HOLD`, read on each integrity cycle. Empty when unknown. A CPU in STOP still answers reads. |
| `tags`, `tagsRefused` | Tags read, and those of them the PLC refuses. |
| `sessions` | Connections made. |
| `reads`, `writes` | Read requests sent and commands written. |
| `errors`, `timeouts`, `exceptions`, `lastError` | Failures, requests without an answer, requests the PLC refused, text of the last failure. |
| `giCount` | Integrity cycles run. |
| `peerIdentity` | Identity of the PLC, when `peerIdentification` is on. |
| `scanRevision`, `scanOff`, `suppressedPoints`, `busiestPoints` | See [Suppressed points](#suppressed-points). |

## Suppressed points

The driver limits the traffic of the points listed in the `pointSuppressions` collection, written by the alarm analytics service for chattering points or by an operator who shelves a point. A change passes at once if none was sent in the last interval of the point. Otherwise the newest value is held and written when the interval ends, so the final state always arrives, at most one interval late, with its own source time. The changes in between are counted and discarded.

- Every entry has an end time that the driver applies by itself. If the entries cannot be read, the driver keeps the ones it has until they end.
- The entries are read when the `scanRevision` field of the driver instance changes, when the node becomes active, and once a minute in case a change was not announced.
- Values held when the link is lost are discarded: they must not make the points valid again.
- `stats.scanRevision` is the revision in use, and `stats.scanOff` tells that the driver can set a scan off. `stats.suppressedPoints`, only present when there are suppressed points, has the `pointKey`, the `changes` received, the values `discarded` and the start of the counting (`since`) of each one. `stats.busiestPoints` has up to ten points of the connection with the most `writes` in the last full minute, and their `changes`. Points below 6 writes per minute are not listed.

**Scan off.** A person can set the scan of a point off for a limited time. The driver then writes no value of it, and marks it as invalid, not topical and blocked. The tag and its address stay. This survives a restart of the driver and a takeover by the other node. It is not read. At the end the driver reads it again.

## Peer identification

With `peerIdentification` on (the default) the driver asks the CPU for its identification when a
session starts, and records it in `stats.peerIdentity`. `keys` holds what is compared: the order
number, type, serial number and firmware of each address (`device|<address>`) and its MAC address
(`mac|<ip>`, when `ipAddresses` has the IP address and the PLC is in the subnet of the host).
Changes are reported as security events, also across a driver restart.

```json
{
  "address": "192.168.0.10:102",
  "ip": "192.168.0.10",
  "mac": "00:1c:06:12:34:56",
  "orderNumber": "6ES7 315-2EH14-0AB0",
  "moduleType": "CPU 315-2 PN/DP",
  "serialNumber": "S C-C2UR28922012",
  "firmwareRevision": "V3.2.6",
  "systemName": "BOILER",
  "moduleName": "CPU 315-2 PN/DP",
  "plantId": "U1",
  "memoryCardSerial": "MMC 267FF11F",
  "protectionLevel": "No Protection",
  "collectedAt": "2026-12-27T12:00:00Z",
  "keys": [
    { "k": "device|192.168.0.10:102", "v": "6ES7 315-2EH14-0AB0 | CPU 315-2 PN/DP | S C-C2UR28922012 | V3.2.6" },
    { "k": "mac|192.168.0.10", "v": "00:1c:06:12:34:56" }
  ]
}
```

Fields the CPU does not report are left out. A device that leaves the question without an answer
in two sessions in a row is not asked again until the driver restarts.

## Security events

S7comm has no authentication or encryption: any host that reaches TCP port 102 can read and write
the PLC. Keep the PLCs on a separate network. The driver reports what it sees to the `secEvents`
collection (see the [database schema](../../docs/schema.md)) with `protocol: "s7"`:

| Kind | When |
|---|---|
| `peer.identified`, `peer.identity_changed`, `peer.mac_changed` | First identification of the PLC, and changes of it (another CPU, or another firmware). |
| `remote.state` | The operating mode of the CPU changed while the driver was running, for example from `RUN` to `STOP`. |
| `access.object_nonexistent` | The PLC does not have the address of a configured tag. |
| `access.read_denied` | The PLC denies the read of a tag, or every request (PUT/GET access is off). |
| `cmd.object_unknown` | A command to an address that does not parse, or that the PLC does not have. |
| `cmd.rejected` | A command refused by the driver or by the PLC. |
| `cmd.stale_time` | A command older than its expiry: not executed. |
| `cmd.unnecessary` | A command to the value the supervised tag already had (the command is still sent). |
| `flood.controls` | More than 10 commands of the connection within 10 seconds. |
| `proto.bad_response` | A malformed answer. |
| `proto.txn_mismatch` | An answer to another request than the one sent. The session is closed. |

A refused tag is reported once while the driver runs; the other repeating conditions once every 10
minutes, with the number of occurrences in `count`.

## Testing

`go test ./...` runs the driver against the in-process S7 server of go-s7comm on loopback ports:
polling, refused tags, commands, loss and return of the PLC, a second address, a CPU without
PUT/GET access and suppressed points. That server has no identification: it was checked, with the
operating mode, against the server of [Snap7](https://snap7.sourceforge.net/). Snap7's server
numbers timers and counters in another way than a CPU, so do not check those with it.
