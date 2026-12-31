# MODBUS Client Driver (Go)

Polls Modbus devices, updates {json:scada} tags and sends commands from the `commandsQueue`
to the devices. It registers as protocol driver **`MODBUS`**, the same name as the former
Node.js driver it replaces, and reads the same configuration documents.

The binary is `bin/modbus-client` (`bin\modbus-client.exe` on Windows). The service keeps its
old name: `modbusclient` under Supervisor and `JSON_SCADA_modbusclient` on Windows.

Transports, value types, byte orders, addressing and logging levels are shared with the
server driver and are described in the [module README](../../README.md).

## Running

```
modbus-client [instance] [logLevel] [configFile]
```

| Argument | Default | Environment override |
|---|---|---|
| instance number | `1` | `JS_MODBUS_INSTANCE` |
| log level, 0 to 3 | `1` | `JS_MODBUS_LOGLEVEL` |
| config file | the first that exists of `../conf/json-scada.json`, `../../conf/json-scada.json`, `c:/json-scada/conf/json-scada.json` | `JS_MODBUS_CONFIG_FILE`, then `JS_CONFIG_FILE` |

A command-line argument takes precedence over its environment variable.

At startup the driver:

1. reads the config file and connects to MongoDB, retrying until it succeeds;
2. creates the `protocolDriverInstances` document for `MODBUS` and this instance number when
   there is none;
3. exits when that instance has `enabled: false`, and keeps checking every 30 seconds;
4. loads the `protocolConnections` with `protocolDriver: "MODBUS"`, this instance number and
   `enabled: true`. When there are none it logs
   `No enabled connections found for driver MODBUS instance N. Exiting.` and exits with code 0.

## Connection configuration (`protocolConnections`)

```js
use json_scada_db_name
db.protocolConnections.insertOne({
  protocolDriver: 'MODBUS',
  protocolDriverInstanceNumber: 1.0,
  protocolConnectionNumber: 3001.0,   // unique across the whole system
  name: 'PLC_AREA_51',
  description: 'Modbus TCP PLC',
  enabled: true,
  commandsEnabled: true,

  connectionMode: 'TCP Active',        // TCP Active | TLS Active | Serial | RTU over TCP | RTU over TLS
  ipAddresses: ['192.168.0.101:502', '192.168.0.102:502'],
  ipAddressLocalBind: '',
  portName: 'COM3',                    // serial only (Linux: /dev/ttyUSB0)
  baudRate: 9600.0, parity: 'Even', stopBits: 'One', handshake: 'None',

  timeoutMs: 1000.0,
  maxRetries: 2.0,
  pollingInterval: 1000.0,
  giInterval: 300.0,
  interRequestDelayMs: 0.0,
  interFrameDelayMs: 0.0,

  maxReadRegisters: 125.0,
  maxReadCoils: 2000.0,
  maxAddressGap: 8.0,

  byteOrder16: 'AB', byteOrder32: 'ABCD', byteOrder64: 'ABCDEFGH', byteOrderStr: 'AB',
  stringEncoding: 'latin1',
  useModiconAddresses: false,
  useMaskWrite: true,

  localCertFilePath: '', privateKeyFilePath: '', privateKeyPassphrase: '',
  peerCertFilePath: '', chainValidation: true, allowOnlySpecificCertificates: false,
  cipherList: '', allowTLSv12: true, allowTLSv13: true,

  autoCreateTags: false,
  topics: ['PLC1_FLOW|hr:4:float32_cdab', 'PLC1_STAT|hr:20:uint16[10]'],

  peerIdentification: true,
  stats: null
})
```

Every key is optional except `protocolDriver`, `protocolDriverInstanceNumber`,
`protocolConnectionNumber` and `enabled`. A missing key, `null`, an empty string or a value of
the wrong type takes the default.

### General

| Key | Default | Meaning |
|---|---|---|
| `protocolConnectionNumber` | `0` | Connection number; tags point to it with `protocolSourceConnectionNumber`. |
| `name` | `MODBUS-<number>` | Prefix of every log line of the connection. |
| `enabled` | `true` | Only enabled connections are loaded. |
| `commandsEnabled` | `true` | When `false`, commands for the connection are ignored and not acknowledged. |
| `peerIdentification` | `true` | Identify the device on every connection into `stats.peerIdentity` and report changes of its identity as security events. See [Peer identification](#peer-identification). |

`keepProtocolRunningWhileInactive` is not a connection key: it is read at start from the
`protocolDriverInstances` document of the driver.

### Transport

| Key | Default | Meaning |
|---|---|---|
| `connectionMode` | `TCP Active` | `TCP Active`, `TLS Active`, `Serial`, `RTU over TCP` or `RTU over TLS`. An unknown value is logged and treated as `TCP Active`. |
| `ipAddresses` | `[]` (`127.0.0.1`) | Addresses of **one** device or gateway, as `host`, `host:port`, `[v6]` or `[v6]:port`. A missing port is 502, or 802 in the TLS modes. After a failure the driver moves to the next address. |
| `ipAddressLocalBind` | empty | Local address (`ip` or `ip:port`) for the outgoing socket. Empty lets the system choose. |
| `portName` | empty | Serial port, such as `COM3` or `/dev/ttyUSB0`. |
| `baudRate` | `9600` | Serial speed. In `RTU over TCP`/`RTU over TLS` it sets the RTU frame timing. |
| `parity` | `Even` | `None`, `Even` or `Odd`. `Mark` and `Space` are not supported: they are logged and treated as `None`. |
| `stopBits` | `One` | `One` or `Two`. `One5` is treated as `Two`. |
| `handshake` | `None` | Flow control is not supported. Any other value is logged and ignored. |

The serial port always uses 8 data bits.

### Timing and polling

| Key | Default | Meaning |
|---|---|---|
| `timeoutMs` | `1000` | Response timeout of one request. The maximum is `600000` ms (10 minutes). The dial timeout is three times the response timeout, bounded to 3 seconds through 10 minutes. |
| `maxRetries` | `2` | Retries of a read that timed out: a read is tried at most `maxRetries + 1` times. Writes are never repeated, since a write whose answer was lost may have been executed. |
| `pollingInterval` | `1000` | Scan cycle in milliseconds, measured from the start of one cycle to the start of the next. |
| `giInterval` | `300` | Integrity cycle in seconds (see [Polling](#polling)). |
| `interRequestDelayMs` | `0` | Pause after each request, for slow lines and gateways. |
| `interFrameDelayMs` | `0` | Not used by this driver: the RTU frame timing comes from `baudRate`. A non-zero value is logged at level 2. |

### Read planning

| Key | Default | Meaning |
|---|---|---|
| `maxReadRegisters` | `125` | Largest register read. Values above 125 are reduced to 125. |
| `maxReadCoils` | `2000` | Largest coil or discrete-input read. Values above 2000 are reduced to 2000. |
| `maxAddressGap` | `8` | Two tags of the same unit and area are read in one request when no more than this many unused addresses separate them. |

### Value encoding

| Key | Default | Meaning |
|---|---|---|
| `byteOrder16` | `AB` | Byte order of 16-bit values whose ASDU names none. |
| `byteOrder32` | `ABCD` | Byte order of 32-bit values. |
| `byteOrder64` | `ABCDEFGH` | Byte order of 64-bit values. |
| `byteOrderStr` | `AB` | Byte order inside each register of a string: `AB` or `BA`. |
| `stringEncoding` | `latin1` | `latin1`, `utf8` or `ascii`. |
| `useModiconAddresses` | `false` | Accept plain 1-based Modicon numbers (`40001`) as object addresses. |
| `useMaskWrite` | `true` | Write a register bit with FC22. When `false`, read the register (FC3) and write it back (FC6). |

### TLS

Used in `TLS Active` and `RTU over TLS`.

| Key | Default | Meaning |
|---|---|---|
| `localCertFilePath` | empty | Client certificate (PEM), sent to the server. Required by servers that verify clients. |
| `privateKeyFilePath` | empty | Private key of that certificate (PEM: PKCS#1, PKCS#8 or EC). When empty, the key is read from the certificate file. |
| `privateKeyPassphrase` | empty | Passphrase of an encrypted key. |
| `peerCertFilePath` | empty | CA certificates that verify the server, or with `allowOnlySpecificCertificates` the server certificates that are accepted. Empty uses the system roots. |
| `chainValidation` | `true` | Verify the server certificate and its host name. When `false`, any server certificate is accepted. A connection that becomes `MODBUS` in the Admin UI is saved with `true`, whatever it is sent: turn it off in a later save. |
| `allowOnlySpecificCertificates` | `false` | Accept only a server whose certificate is one of those in `peerCertFilePath`. The host name is not checked, and the chain is checked only when `chainValidation` is `true`. With an empty `peerCertFilePath` the driver does not connect and logs `connect failed`. |
| `cipherList` | empty | OpenSSL-style list of TLS 1.2 cipher suites, separated by `:` or `,`. Empty uses the Go defaults. TLS 1.3 suites cannot be restricted. |
| `allowTLSv12` | `true` | Allow TLS 1.2. |
| `allowTLSv13` | `true` | Allow TLS 1.3. With both `false` the connection fails. |

### Automatic tag creation

| Key | Default | Meaning |
|---|---|---|
| `autoCreateTags` | `false` | Create the tags named in `topics` that do not exist yet, at startup. |
| `topics` | `[]` | Tag descriptors, see [Automatic tag creation](#automatic-tag-creation-1). |

## Tag configuration (`realtimeData`)

```js
db.realtimeData.updateOne({ tag: 'A_TAG_NAME' }, {
  $set: {
    protocolSourceConnectionNumber: 3001.0,
    protocolSourceCommonAddress: 1.0,
    protocolSourceObjectAddress: 'hr:4',
    protocolSourceASDU: 'float32_cdab',
    protocolSourceCommandDuration: 0.0,
    protocolSourceCommandUseSBO: false,
    kconv1: 1.0,
    kconv2: 0.0
  }
})
```

| Field | Meaning |
|---|---|
| `protocolSourceConnectionNumber` | The connection that reads the tag. |
| `protocolSourceCommonAddress` | Modbus unit id, 0 to 255. For a supervised tag, missing or out of range is 1. A command needs an integer unit id; unit 0 is broadcast and is valid only for commands. |
| `protocolSourceObjectAddress` | `area:offset[.bN]`, such as `hr:4`, `ir:20`, `co:5`, `di:3`, `hr:100.b7`. |
| `protocolSourceASDU` | Value type with an optional byte order: `uint16`, `int32_le`, `float32_cdab`, `string:16`. Empty means `bool` on `co`/`di` and `uint16` on `hr`/`ir`. |
| `kconv1`, `kconv2` | Scaling: `value = raw * kconv1 + kconv2`. On `co`/`di`, `kconv1 = -1` inverts the state. |

Tags with `origin: "command"` are not read. A tag whose address or ASDU cannot be parsed is
skipped and logged at level 2. Tag bindings are reloaded every 60 seconds while the node is
active, so new and changed tags are picked up without a restart.

## Polling

Tags are grouped by unit id and area and sorted by address. Neighbouring tags become one read
request when the gap between them is at most `maxAddressGap` and the request stays within
`maxReadRegisters` or `maxReadCoils`. Each block is read with FC1, FC2, FC3 or FC4.

Each value is written to the tag's `sourceDataUpdate`:

| Field | Value |
|---|---|
| `valueAtSource` | The scaled number. Strings write 0, booleans write 0 or 1. |
| `valueStringAtSource` | The value as text. |
| `valueJsonAtSource` | For `bitstring16`, the 16 bits, least significant first; otherwise `null`. |
| `asduAtSource` | The value type and byte order, such as `float32_cdab`. |
| `causeOfTransmissionAtSource` | `"20"` on an integrity cycle, `"3"` otherwise. |
| `invalidAtSource` | `true` for a float NaN or infinity, or a BCD digit above 9. |
| `timeTag` | Time of the read. |
| `timeTagAtSource`, `timeTagAtSourceOk` | `null` and `false`: Modbus carries no timestamps. |
| `transientAtSource` | `false`. |
| `originator` | `MODBUS\|<connection number>`. |

A block whose content did not change since the last read is not written again. Every
`giInterval` seconds, and on the first cycle after a connection, the integrity cycle writes all
values whatever they are. Re-reading the tag list (every 60 seconds) keeps this cache for every
block whose tags and decoding did not change. When writing to `realtimeData` fails, the next
cycle writes every value, and every invalidation, again.

A block that fails (timeout, exception, transport error) marks its tags invalid
(`invalidAtSource: true` in `sourceDataUpdate`, with the last value) once, and they become valid again with the next good
read. An exception does not drop the connection: the device answered.

## Connection handling

The driver connects to the first address in `ipAddresses`. The status turns `connected` once the
device answers a request (an exception counts), or at once when the connection has no tags. The
link is considered down when it cannot connect, or when a whole poll cycle gets no answer: every
block timed out or hit a transport error. A peer that accepts the connection and never answers
is therefore a lost link. A cycle stops at the first transport error, or after 3 blocks in a row
timed out, while nothing has answered yet. The driver then:

- marks every tag of the connection invalid, once per outage (again on the next attempt when that
  write failed);
- moves to the next address in `ipAddresses`;
- waits before the next attempt: 1 second, doubling up to 30 seconds, and back to 1 second after
  a connection on which the device answered.

When a node becomes standby in a redundant pair, connections stop unless
`keepProtocolRunningWhileInactive` is `true`.

## Commands

Inserts into `commandsQueue` with this connection's `protocolSourceConnectionNumber` are sent
to the device while the connection runs. They are executed only when:

- `commandsEnabled` is `true` (otherwise the command is ignored);
- this node is the active one of a redundant pair (otherwise the command is ignored, and the
  active node executes it);
- the command has a `timeTag` (a BSON date) less than 10 seconds old (otherwise `command without
  a valid timeTag` or `command expired`);
- the link is up (otherwise `connection down`).

These are checked again right before each write, after any wait for the link or the read of a
read-modify-write: a command that expired meanwhile is not sent, nor one received before the
node lost and regained the active role. A standby node that keeps polling writes nothing to
`realtimeData`.

The command watch resumes its change stream after a MongoDB error, so commands inserted during
the outage are delivered (and refused when expired). When MongoDB can no longer resume it, this
is logged and the stream starts from the present.

Commands are executed one at a time, in the order they were inserted. Commands still queued when
the connection stops are acknowledged `connection down`.

The value is sent with the function the address and type call for. Only `co` and `hr` can be
written; a command for `di` or `ir` is refused. The command also needs:

- an integer unit id, 0 to 255, in `protocolSourceCommonAddress`; it is never defaulted, so only
  an explicit 0 broadcasts;
- a finite numeric `value` (ON/OFF commands send ON for any number but 0), or `valueString` for a
  string point;
- a value the register type holds after scaling (no wrapping or saturation).

Register bit writes follow the byte order: the bit written is the bit a poll reads.

| Target | Function |
|---|---|
| `co` area | FC5 Write Single Coil. `kconv1 = -1` inverts. |
| Register bit `hr:N.bB` | FC22 Mask Write Register, or with `useMaskWrite: false` FC3 then FC6. |
| A register with ASDU `bool` | FC6 Write Single Register, 1 or 0. `kconv1 = -1` inverts. |
| One 16-bit register (`uint16`, `int16`, `bcd16`, `bitstring16`) | FC6 Write Single Register |
| Multi-register values and strings | FC16 Write Multiple Registers |

The scaling is inverted: `raw = (value - kconv2) / kconv1`. The `kconv1` and `kconv2` come from
the supervised tag whose `_id` is the command's `pointKey`, then from the command document, then
default to 1 and 0. A string command sends `valueString`.

The driver updates the command document with `delivered: true`, `ack`, `ackTimeTag` and
`resultDescription`:

| `resultDescription` | `ack` |
|---|---|
| `OK` | `true` |
| `OK (broadcast, no confirmation)` (unit 0) | `true` |
| `response timeout` | `false` |
| `Modbus exception 02 ILLEGAL DATA ADDRESS (FC 6)` and the like | `false` |
| an encoding error, such as a value out of range for the type | `false` |
| `area di is read-only`, `area ir is read-only` | `false` |
| `invalid value for an ON/OFF command: <value>`, `invalid value for a numeric command: <value>` | `false` |
| `invalid unit id (protocolSourceCommonAddress): <value>` | `false` |
| `a string point needs valueString` | `false` |
| `command without a valid timeTag`, `this node is no longer the active one` | `false` |
| `command expired`, `connection down` | `false` |

Modbus has no end-to-end confirmation: `ack: true` means the device answered the write.

A broadcast (unit 0) is not answered by the devices. The driver waits 100 ms (or `timeoutMs`
when shorter) and acknowledges it. A register bit write to unit 0 always uses FC22, because the
register cannot be read back first.

Commands go ahead of the poll queue: a command waits only for the request in progress.

A register read with ASDU `bool` is ON when it is not zero; `kconv1 = -1` inverts.

## Automatic tag creation

With `autoCreateTags: true`, each entry of `topics` describes tags to create when no tag of that
name exists:

```
TAG_NAME|<area>:<offset>:<type[_byteorder]>[count]
```

- `PLC1_FLOW|hr:4:float32_cdab` creates `PLC1_FLOW` at `hr:4`.
- `PLC1_STAT|hr:20:uint16[10]` creates `PLC1_STAT[0]` to `PLC1_STAT[9]` at `hr:20` to `hr:29`.
  For multi-register types the addresses step by the register count.
- `PLC1_FLOW|hr:4:float32|cdab` is the same as `PLC1_FLOW|hr:4:float32_cdab`.

New tags get the next free `_id` (the highest `_id` plus one), unit id 1, `origin: "supervised"`,
`invalid: true`, `group1` set to the connection name, `description` `<connection>~<tag>`, and type
`digital` (bit areas and `bool`), `string`, or `analog`. Digital tags are events and get the state
and event texts `TRUE` and `FALSE`. A descriptor
that cannot be parsed is logged at level 1 and skipped.

## Statistics

While the node is active, every 5 seconds the driver writes the connection's `stats`:

| Field | Meaning |
|---|---|
| `status` | `connecting`, `connected` (the device answers), `disconnected` or `stopped`. `stats.isConnected` is `true` while `connected`. |
| `connectedTo` | `tcp://host:port`, `tls://host:port` or `serial://port@baud`. |
| `requests` | Block reads sent. |
| `errors` | Transport errors. |
| `timeouts` | Timed-out attempts, each retry included. |
| `exceptions` | Exception responses. |
| `lastError` | Text of the last failure. |
| `giCount` | Integrity cycles run. |
| `peerIdentity` | The device's identity, when `peerIdentification` is on. See [Peer identification](#peer-identification). |
| `scanRevision`, `scanOff`, `suppressedPoints`, `busiestPoints` | See [Suppressed points](#suppressed-points). |
| `nodeName`, `timeTag` | The node that wrote the stats, and when. |

## Suppressed points

The driver limits the traffic of the points listed in the `pointSuppressions` collection, written by the alarm analytics service for chattering points or by an operator who shelves a point. A change is written at once if none was written in the last interval of the point. Otherwise it waits for the first read after the interval, so the final state always arrives, at most one interval late. The changes in between are counted and discarded.

- Every entry has an end time that the driver applies by itself. If the entries cannot be read, the driver keeps the ones it has until they end.
- The entries are read when the `scanRevision` field of the driver instance changes, when the node becomes active, and once a minute in case a change was not announced.
- `stats.scanRevision` is the revision in use, and `stats.scanOff` tells that the driver can set a scan off. `stats.suppressedPoints`, only present when there are suppressed points, has the `pointKey`, the `changes` received, the values `discarded` and the start of the counting (`since`) of each one. `stats.busiestPoints` has up to ten points of the connection with the most `writes` in the last full minute, and their `changes`. Points below 6 writes per minute are not listed.

**Scan off.** A person can set the scan of a point off for a limited time. The driver then writes no value of it, and marks it as invalid, not topical and blocked. The tag and its address stay, so `autoCreateTags` creates no second tag. This survives a restart of the driver and a takeover by the other node. It is left out of the block reads, which are planned again. At the end it is read again.

Normally a block writes all its tags when any of its data changed. In a block with a suppressed point, each other tag is written only when its own data changed.

## Peer identification

With `peerIdentification` on (the default), each time a connection is established the driver
identifies the device as soon as it first answers a poll:

- for each unit id it polls (at most 8), Read Device Identification (FC43/14, regular
  category: `VendorName`, `ProductCode`, `MajorMinorRevision`, `VendorUrl`, `ProductName`,
  `ModelName`, `UserApplicationName`), or Report Server ID (FC17) when the device refuses FC43 (compared without the run indicator status byte,
  so a device that stops or starts is not a changed identity).
  A unit that does not answer ends the identification of the others. These requests use the
  connection's `timeoutMs`, are not retried, and count in no statistic;
- in the TCP and TLS modes, the MAC address of the device's IP from the operating system's
  neighbour (ARP) table. A device behind a router shows the router's MAC;
- in the TLS modes, the device's certificate.

The identity goes to `stats.peerIdentity`. `keys` holds what is compared: on a new
connection a change of a unit's identification, of the MAC address or of the certificate is
reported as a security event (`peer.identity_changed`, `peer.mac_changed`, `tls.cert_changed`).
The comparison starts from the identity stored in `stats`, so a change across a driver
restart is seen too. The first identification is reported as `peer.identified`.

```json
{
  "collectedAt": "2026-11-22T12:00:00Z",
  "address": "192.168.0.20:502",
  "ip": "192.168.0.20",
  "mac": "00:1a:2b:3c:4d:5e",
  "units": [
    {
      "unitId": 1,
      "method": "FC43/14",
      "conformityLevel": 130,
      "objects": { "VendorName": "ACME", "ProductCode": "PLC-100", "MajorMinorRevision": "V2.10" }
    }
  ],
  "keys": [
    { "k": "unit:1", "v": "ACME | PLC-100 | V2.10" },
    { "k": "mac", "v": "00:1a:2b:3c:4d:5e" }
  ]
}
```

## Security events

The driver reports unexpected or suspicious conditions to the `secEvents` collection (see
`docs/schema.md`), listed by the Security Events viewer of the Admin UI. go-modbus's client
reports no events of its own; these come from the driver, except where the source is the
library's log of a mismatched response.

| Kind | When |
|---|---|
| `tls.cert_rejected`, `tls.handshake_failed` | The device's certificate was refused (with its subject, issuer and fingerprint when known), or the handshake failed otherwise. |
| `peer.identified`, `peer.identity_changed`, `peer.mac_changed`, `tls.cert_changed` | First identification of the device, and changes of it (see [Peer identification](#peer-identification)). |
| `access.object_nonexistent` | The device answered ILLEGAL DATA ADDRESS to a configured read (once per block and connection). |
| `access.unrecognized_service` | The device answered ILLEGAL FUNCTION to a configured read. |
| `proto.bad_response`, `proto.bad_frame`, `proto.unit_mismatch`, `proto.txn_mismatch` | A malformed response (MBAP length, protocol id), a bad CRC or LRC or a short frame, a response from another unit id, a response with an unexpected transaction id (not reported shortly after a timeout, when it is a late answer). |
| `cmd.object_unknown` | A command with an address or ASDU that does not parse, or answered ILLEGAL DATA ADDRESS by the device. |
| `cmd.rejected` | A command refused by the driver (read-only area, invalid value) or by the device (another exception). |
| `cmd.stale_time` | A command older than its expiry: not executed (replayed or delayed). |
| `flood.controls` | More than 10 commands to the device within 10 seconds. |
| `cmd.unnecessary` | An ON/OFF command to the state its supervised point already was in (the command tag's `supervisedOfCommand`, read from `realtimeData`; only a value last updated before the command was sent counts). Checked in the background; the command is still sent without delay. |

A repeating condition (a link that keeps refusing a certificate, a noisy serial line) is
reported once every 10 minutes, with the number of occurrences in `count`.

## Troubleshooting

| Symptom | Check |
|---|---|
| `connect failed (tcp://...)` repeating | Address, port and firewall. The wait between attempts grows to 30 seconds. |
| All tags invalid, `read failed ... ILLEGAL DATA ADDRESS` | The device does not have those addresses. Check `0`-based offsets against the device map, or set `useModiconAddresses`. Reduce `maxAddressGap` when the gap between tags crosses addresses the device refuses. |
| Values look swapped or huge | The byte order. Try `_cdab` (word swap) or `_badc` (byte swap) on the ASDU, or set `byteOrder32`. |
| Timeouts on a serial line | `baudRate`, `parity`, `stopBits` and the unit id. Raise `timeoutMs` or `interRequestDelayMs` for slow devices. |
| TLS handshake fails | Run at log level 3. Check that `peerCertFilePath` holds the CA that signed the server certificate, and that the server name matches the certificate, or use `allowOnlySpecificCertificates`. |
| Commands never acknowledged | `commandsEnabled`, and whether this node is the active one. |

At log level 3 every request is traced with its decoded PDU and the response hex:

```
PLC_AREA_51: TX unit=1 fc=3 READ_HOLDING_REGISTERS addr=0 qty=2 | PDU: 03 00 00 00 02
PLC_AREA_51: RX unit=1 fc=3 READ_HOLDING_REGISTERS bytes=4 | PDU: 03 04 04 D2 00 00
PLC_AREA_51:   PLC1_FLOW [hr:0 float32_cdab] = 12.34
```
