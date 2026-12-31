# MODBUS_SERVER Driver (Go)

Serves {json:scada} tags to third-party Modbus masters and relays their writes back into
{json:scada} as commands. It registers as protocol driver **`MODBUS_SERVER`**, the same name as
the former Node.js driver it replaces, and reads the same configuration documents.

The binary is `bin/modbus-server` (`bin\modbus-server.exe` on Windows). The service keeps its
old name: `modbusserver` under Supervisor and `JSON_SCADA_modbusserver` on Windows.

Transports, value types, byte orders, addressing and logging levels are shared with the
client driver and are described in the [module README](../../README.md).

## Running

```
modbus-server [instance] [logLevel] [configFile]
```

| Argument | Default | Environment override |
|---|---|---|
| instance number | `1` | `JS_MODBUSSRV_INSTANCE` |
| log level, 0 to 3 | `1` | `JS_MODBUSSRV_LOGLEVEL` |
| config file | the first that exists of `../conf/json-scada.json`, `../../conf/json-scada.json`, `c:/json-scada/conf/json-scada.json` | `JS_MODBUSSRV_CONFIG_FILE`, then `JS_CONFIG_FILE` |

A command-line argument takes precedence over its environment variable.

At startup the driver:

1. reads the config file and connects to MongoDB, retrying until it succeeds;
2. creates the `protocolDriverInstances` document for `MODBUS_SERVER` and this instance number
   when there is none;
3. exits when that instance has `enabled: false`, and keeps checking every 30 seconds;
4. loads the `protocolConnections` with `protocolDriver: "MODBUS_SERVER"`, this instance
   number and `enabled: true`. When there are none it logs
   `No enabled connections found for driver MODBUS_SERVER instance N. Exiting.` and exits with
   code 0.

The server takes part in redundancy like the client: it listens only on the active node,
unless `keepProtocolRunningWhileInactive` is `true`.

## Connection configuration (`protocolConnections`)

```js
use json_scada_db_name
db.protocolConnections.insertOne({
  protocolDriver: 'MODBUS_SERVER',
  protocolDriverInstanceNumber: 1.0,
  protocolConnectionNumber: 3101.0,
  name: 'MODBUS_SRV_1',
  description: 'Modbus TCP slave for external SCADA',
  enabled: true,
  commandsEnabled: true,

  connectionMode: 'TCP Passive',       // TCP Passive | TLS Passive | Serial |
                                       // RTU over TCP Passive | RTU over TLS Passive
  ipAddressLocalBind: '0.0.0.0:502',
  maxClientConnections: 8.0,
  clientIdleTimeoutMs: 60000.0,
  ipAddresses: [],

  portName: 'COM4', baudRate: 9600.0, parity: 'Even', stopBits: 'One', handshake: 'None',
  interFrameDelayMs: 0.0,

  serverUnitIds: [1.0],
  strictUnitId: false,
  serveUnmappedAsZero: false,

  byteOrder16: 'AB', byteOrder32: 'ABCD', byteOrder64: 'ABCDEFGH', byteOrderStr: 'AB',
  stringEncoding: 'latin1',
  useModiconAddresses: false,
  invalidValuePolicy: 'last',
  allowWritesToSupervised: false,

  localCertFilePath: '', privateKeyFilePath: '', privateKeyPassphrase: '',
  peerCertFilePath: '', chainValidation: true,
  allowOnlySpecificCertificates: false, cipherList: '',
  allowTLSv12: true, allowTLSv13: true,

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
| `protocolConnectionNumber` | `0` | Connection number; tags point to it with `protocolDestinationConnectionNumber`. |
| `name` | `MODBUS_SERVER-<number>` | Prefix of every log line of the connection, and part of the relayed commands' `originatorUserName`. |
| `enabled` | `true` | Only enabled connections are loaded. |
| `commandsEnabled` | `true` | When `false`, every write is answered with exception 01 ILLEGAL FUNCTION. |
| `peerIdentification` | `true` | Record the identity of every master (address, MAC address, certificate) in `stats.peerIdentity` and report its changes as security events. See [Peer identification](#peer-identification). |

`keepProtocolRunningWhileInactive` is not a connection key: it is read at start from the
`protocolDriverInstances` document of the driver.

### Transport

| Key | Default | Meaning |
|---|---|---|
| `connectionMode` | `TCP Passive` | `TCP Passive`, `TLS Passive`, `Serial`, `RTU over TCP Passive` or `RTU over TLS Passive`. An unknown value is logged and treated as `TCP Passive`. |
| `ipAddressLocalBind` | `0.0.0.0:502` | Listening address, `ip`, `ip:port`, `[v6]` or `[v6]:port`. A missing port is 502, or 802 in the TLS modes. |
| `maxClientConnections` | `8` | Masters connected at the same time. A further master is disconnected at once. `0` means no limit. |
| `clientIdleTimeoutMs` | `60000` | A master that sends nothing for this long is disconnected. `0` disables the timeout. |
| `ipAddresses` | `[]` | Masters allowed to connect, by IP address. Empty allows any. |
| `portName` | empty | Serial port, such as `COM4` or `/dev/ttyUSB0`. |
| `baudRate` | `9600` | Serial speed; also sets the RTU frame timing in the RTU modes. |
| `parity` | `Even` | `None`, `Even` or `Odd`. `Mark` and `Space` are not supported: they are logged and treated as `None`. |
| `stopBits` | `One` | `One` or `Two`. `One5` is treated as `Two`. |
| `handshake` | `None` | Flow control is not supported. Any other value is logged and ignored. |
| `interFrameDelayMs` | `0` | Silence that ends an RTU request frame, in milliseconds. `0` means 3.5 character times at `baudRate`, rounded up, at least 2 ms on a serial port and at least 100 ms in `RTU over TCP/TLS Passive`, where TCP may deliver a frame in pieces. A frame whose length is known from its function code ends without waiting for the gap. |

The serial port always uses 8 data bits. When the listening socket or the serial port cannot be
opened, the driver logs it and tries again every 5 seconds.

### Unit ids and unmapped addresses

| Key | Default | Meaning |
|---|---|---|
| `serverUnitIds` | `[1]` | Unit ids the server answers when `strictUnitId` is `true`, besides the unit ids that have mapped tags. |
| `strictUnitId` | `false` | When `true`, a request for any other unit id gets no answer, as on a multi-drop line. When `false`, every unit id is answered. |
| `serveUnmappedAsZero` | `false` | When `true`, reading an address no tag maps returns 0. When `false`, it returns exception 02 ILLEGAL DATA ADDRESS. |

Unit 0 (broadcast) is always accepted. In the RTU modes a request to unit 0 is executed and not
answered.

### Value encoding

| Key | Default | Meaning |
|---|---|---|
| `byteOrder16` | `AB` | Byte order of 16-bit values whose ASDU names none. |
| `byteOrder32` | `ABCD` | Byte order of 32-bit values. |
| `byteOrder64` | `ABCDEFGH` | Byte order of 64-bit values. |
| `byteOrderStr` | `AB` | Byte order inside each register of a string: `AB` or `BA`. |
| `stringEncoding` | `latin1` | `latin1`, `utf8` or `ascii`. |
| `useModiconAddresses` | `false` | Accept plain 1-based Modicon numbers (`40001`) as object addresses. |
| `invalidValuePolicy` | `last` | What an invalid tag serves: `last` keeps the last value, `zero` serves 0. Modbus has no quality flags. |
| `allowWritesToSupervised` | `false` | When `true`, a write to an address that only a supervised tag maps stores the written value in the server's register bank (not in the tag) instead of being refused. The tag's next value overwrites it. |

### TLS

Used in `TLS Passive` and `RTU over TLS Passive`.

| Key | Default | Meaning |
|---|---|---|
| `localCertFilePath` | empty | Server certificate (PEM). Required. |
| `privateKeyFilePath` | empty | Private key of that certificate (PEM: PKCS#1, PKCS#8 or EC). When empty, the key is read from the certificate file. |
| `privateKeyPassphrase` | empty | Passphrase of an encrypted key. |
| `peerCertFilePath` | empty | CA certificates that verify the masters, or with `allowOnlySpecificCertificates` the master certificates that are accepted. Empty uses the system roots. |
| `chainValidation` | `true` | Require a client certificate and verify it. When `false`, no client certificate is requested. A connection that becomes `MODBUS_SERVER` in the Admin UI is saved with `true`, whatever it is sent: turn it off in a later save. |
| `allowOnlySpecificCertificates` | `false` | Require a client certificate that is one of those in `peerCertFilePath`. Its chain is checked only when `chainValidation` is `true`. With an empty `peerCertFilePath` the listener fails, is logged as `listen failed`, and is retried every 5 seconds. |
| `cipherList` | empty | OpenSSL-style list of TLS 1.2 cipher suites, separated by `:` or `,`. Empty uses the Go defaults. TLS 1.3 suites cannot be restricted. |
| `allowTLSv12` | `true` | Allow TLS 1.2. |
| `allowTLSv13` | `true` | Allow TLS 1.3. With both `false` the listener fails, is logged as `listen failed`, and is retried every 5 seconds. |

## Tag distribution (`protocolDestinations`)

A tag is served by adding an entry to its `protocolDestinations` array:

```js
db.realtimeData.updateOne({ tag: 'A_TAG_NAME' }, {
  $push: {
    protocolDestinations: {
      protocolDestinationConnectionNumber: 3101.0,
      protocolDestinationCommonAddress: 1.0,
      protocolDestinationObjectAddress: 'hr:100',
      protocolDestinationASDU: 'float32_cdab',
      protocolDestinationKConv1: 1.0,
      protocolDestinationKConv2: 0.0,
      protocolDestinationGroup: 0.0,
      protocolDestinationHoursShift: 0.0
    }
  }
})
```

| Field | Meaning |
|---|---|
| `protocolDestinationConnectionNumber` | The server connection. |
| `protocolDestinationCommonAddress` | Unit id the tag lives under, 0 to 255. Missing or out of range is 1. |
| `protocolDestinationObjectAddress` | `area:offset[.bN]`, such as `hr:100`, `ir:5`, `co:3`, `di:0`, `hr:200.b4`. |
| `protocolDestinationASDU` | Value type with an optional byte order. Empty means `bool` on `co`/`di` and `uint16` on `hr`/`ir`. |
| `protocolDestinationKConv1`, `protocolDestinationKConv2` | Scaling of the served value: `served = value * KConv1 + KConv2`. On `co`/`di`, `KConv1 = -1` inverts the state. |
| `protocolDestinationGroup`, `protocolDestinationHoursShift` | Not used by this driver. |

- A **supervised** tag is readable in any area.
- A **command** tag (one with `origin: "command"`, or a `protocolSourceConnectionNumber`) mapped
  to `co` or `hr` makes that address **writable**: a master's write becomes a command for the
  tag.
- A supervised tag and its command twin may share an address. A read returns the status, a write
  sends the command.
- Several register bit tags (`hr:N.b0`, `hr:N.b1`, ...) may share a register. Each bit receives
  its own writes.
- Tags are mapped in `_id` order. When two tags claim the same address of a unit, the later one
  overwrites the served value, the first command tag receives the writes (a supervised tag only
  when no command tag claims the address), and the overlap is logged at level 2. A destination whose address or ASDU cannot be parsed is skipped and logged
  at level 2.

## Serving reads

Values are encoded into in-memory register and coil banks, one set per unit id. The banks are
loaded at start, kept current from a `realtimeData` change stream, and rebuilt every 5 minutes
and whenever a tag newly gains a destination on this connection. A read never waits for MongoDB.

The change stream only follows the processed values (`cs_data_processor` writes) of the mapped
tags, plus any change of `protocolDestinations`, inserts and replaces; MongoDB filters out the
other updates before reading the document. When a rebuild changes the set of mapped tags, the
stream reopens right after its last event (logged at level 2: `rt change stream reopened for the
new tag set`). When the stream fails, the map is rebuilt as soon as a new stream is open, so
changes made in between are not missed; the same happens once at start. Values that change while
a rebuild reads `realtimeData` are applied on top of it.

The served value is the tag's `value` (or `valueString` for strings) scaled with
`protocolDestinationKConv1/2` only: `value` already is the engineering value, so the tag's own
`kconv1/kconv2` is not applied again. A register bit (`hr:N.bB`) sets or clears one bit of the
served register.

Functions served: FC1, FC2, FC3, FC4 (reads), FC5, FC6, FC15, FC16, FC22 (writes). Any other
function code is answered with exception 01 ILLEGAL FUNCTION. Reads of unmapped addresses return
exception 02 unless `serveUnmappedAsZero` is `true`.

## Handling writes (command relay)

A write to a mapped command address:

1. is decoded with the address's ASDU and byte order;
2. becomes a command value, applying **both** the destination scaling and the tag's scaling,
   according to the tag's `type`:
   - `digital`: forced to 1 or 0, then inverted when exactly one of
     `protocolDestinationKConv1` and `kconv1` is -1 (two -1 cancel);
   - `analog`: `(written * protocolDestinationKConv1 + protocolDestinationKConv2) * kconv1 + kconv2`;
   - `string`: the decoded text in `valueString`, `value` 0;
3. is inserted into `commandsQueue` with the tag's own `protocolSource*` routing, so whichever
   client driver owns the tag (Modbus, IEC 104, DNP3, ...) sends it to the field;
4. is answered to the master once the insert is confirmed, or with exception 04 SERVER DEVICE
   FAILURE when it fails (5 s limit). Delivery to the field device is not waited for: Modbus
   cannot wait for an end-to-end confirmation. A request that reaches several command points
   inserts them in address order and stops at the first failure; those already inserted stay
   queued.

The inserted document:

```json
{
  "protocolSourceConnectionNumber": 3001.0,
  "protocolSourceCommonAddress": 1.0,
  "protocolSourceObjectAddress": "hr:300",
  "protocolSourceASDU": "int16",
  "protocolSourceCommandDuration": 0.0,
  "protocolSourceCommandUseSBO": false,
  "pointKey": 1234.0,
  "tag": "KAW2_CB1_CMD",
  "timeTag": "2026-01-01T00:00:00Z",
  "value": 42.0,
  "valueString": "42",
  "originatorUserName": "Protocol connection: MODBUS_SRV_1",
  "originatorIpAddress": "192.168.0.50:49812"
}
```

`timeTag` is a BSON date. `protocolSourceObjectAddress` and `protocolSourceASDU` are copied as
stored on the tag, numbers included, and so are `protocolSourceCommandDuration` and
`protocolSourceCommandUseSBO` (0 and `false` when the tag has none).

How each write function is mapped:

| Function | Behaviour |
|---|---|
| FC5 | The coil's command tag. |
| FC15 | Each command tag whose address is in the written range. |
| FC6 | The register's command tag, which must start at that register and occupy only it (a 32-bit or longer value needs FC16). On a register of bit tags, every bit tag, each with its bit of the written value. |
| FC16 | Each command tag the written range covers **completely**; a tag written only in part is skipped. Bit tags as for FC6. |
| FC22 | The register bit command tags (`hr:N.bB`) whose bit the masks change (`andMask` bit 0). The resulting bit is `(current AND andMask) OR (orMask AND NOT andMask)`, the current bit being the served one. |

A write reaches a register's command tag first, then its bit command tags, then a supervised tag.
Every address a write reaches is checked before anything is relayed: one refused address refuses
the whole request.

Write outcomes:

| Situation | Answer |
|---|---|
| Relayed | Normal response |
| Stored in a supervised tag's address (`allowWritesToSupervised: true`) | Normal response |
| No tag at the address; FC6 to part of a multi-register tag; FC16 that covers no tag completely; FC22 that changes no mapped bit | Exception 02 ILLEGAL DATA ADDRESS |
| A supervised tag, with `allowWritesToSupervised: false` | Exception 01 ILLEGAL FUNCTION |
| `commandsEnabled: false` | Exception 01 ILLEGAL FUNCTION |
| The written registers cannot be decoded as the ASDU (invalid BCD, NaN, infinity), or the command value is not finite | Exception 03 ILLEGAL DATA VALUE |
| The command cannot be inserted into `commandsQueue` | Exception 04 SERVER DEVICE FAILURE |
| An FC5 value other than 0x0000 or 0xFF00 | Exception 03 ILLEGAL DATA VALUE |

Refused writes are logged at level 1 with the reason. A failed `commandsQueue` insert is logged
at level 1; the master has already been answered.

## Statistics

While the node is active, every 5 seconds the driver writes the connection's `stats`:

| Field | Meaning |
|---|---|
| `status` | `listening`, `listen failed` or `stopped`. |
| `clients` | Masters connected now. On a serial port, 1 while a master has sent a request within `clientIdleTimeoutMs` (any time since the port opened when that is 0), else 0. `stats.isConnected` is `true` while `clients` is above 0. |
| `reads` | Read requests served. |
| `writes` | Write requests received. |
| `exceptions` | Exception responses sent. |
| `lastError` | Text of the last listener error. |
| `peerIdentity` | The masters' identities, when `peerIdentification` is on. See [Peer identification](#peer-identification). |
| `nodeName`, `timeTag` | The node that wrote the stats, and when. |

## Peer identification

Masters do not answer requests, so a master is identified by what the server sees of it. With
`peerIdentification` on (the default), on every master's connection the driver records its
address, the MAC address of its IP from the operating system's neighbour (ARP) table (a master
behind a router shows the router's MAC) and, in the TLS modes, its certificate.

`stats.peerIdentity` holds `clients`, the identity of each master connected now, and `known`,
the last identity of every master IP seen (the 64 most recent). On a new connection from a
known IP, a change of the MAC address or of the certificate is reported as a security event
(`peer.mac_changed`, `tls.cert_changed`); the first connection from an IP is reported as
`peer.identified`. `known` is read back from `stats` at start, so a change across a driver
restart is seen too. Nothing is recorded on a serial port.

```json
{
  "clients": [
    {
      "address": "192.168.0.50:49812",
      "ip": "192.168.0.50",
      "mac": "00:1a:2b:3c:4d:5e",
      "connectedAt": "2026-11-22T12:00:00Z"
    }
  ],
  "known": [
    { "ip": "192.168.0.50", "mac": "00:1a:2b:3c:4d:5e", "lastSeen": "2026-11-22T12:00:00Z" }
  ]
}
```

## Security events

The driver reports unexpected or suspicious conditions to the `secEvents` collection (see
`docs/schema.md`), listed by the Security Events viewer of the Admin UI. go-modbus's server
listens behind the driver's front-end, so of its events (`source: "library"`) the driver keeps
those about requests and the server itself (`proto.bad_mbap`, `proto.bad_pdu`,
`dos.write_stall`, `conn.accept_error`, `meta.*`), naming the real master, and reports the
connections itself:

| Kind | When |
|---|---|
| `conn.unexpected` | A master not in `ipAddresses`, or a connection to the internal protocol server port that did not come through the listener. |
| `conn.rejected_limit` | `maxClientConnections` reached. |
| `tls.cert_rejected`, `tls.handshake_failed` | A client certificate refused (with its subject, issuer and fingerprint when known), or another handshake failure. |
| `peer.identified`, `peer.mac_changed`, `tls.cert_changed` | First connection from an IP, and changes of its identity (see [Peer identification](#peer-identification)). |
| `access.object_nonexistent` | A read of addresses without points (answered exception 02). |
| `access.scan` | More than 20 such reads from one IP within a minute. |
| `access.unit_unknown` | A request to a unit id not in `serverUnitIds` and without points (with `strictUnitId`, not answered). Not reported on a serial port, where the requests to the other slaves of the bus are normal. |
| `access.unrecognized_service` | A function code the server does not serve. |
| `access.enumeration` | Report Server ID (FC17), Read Device Identification (FC43) or a diagnostics (FC8) request. |
| `ctrl.restart` | Diagnostics that restart or silence the device: restart communications, force listen only, clear counters (refused: the server does not serve FC8). |
| `file.read`, `file.write` | Read or write file record (FC20, FC21; refused). |
| `cmd.object_unknown` | A write to addresses without points. |
| `cmd.rejected` | A write refused: commands disabled, a supervised point without `allowWritesToSupervised`, a value that does not decode, FC6 to part of a multi-register value. |
| `ctrl.setting_edit` | A write stored in a supervised point (`allowWritesToSupervised`). |
| `flood.controls` | More than 10 commands relayed from one IP within 10 seconds. |
| `cmd.unnecessary` | An ON/OFF command to the state its supervised point already was in (a value last updated before the command arrived; a later one may be the command's own result). Checked in the background; the command is still relayed. |
| `proto.bad_frame` | RTU frames dropped for a bad CRC, or for being longer than any request (264 bytes). |

A repeating condition of one master (the same unit, addresses or function code) is reported
once every 10 minutes, with the number of occurrences in `count`. Modbus has no sequence
numbers a server could check: a replayed request is seen only as a flood or an unnecessary
command.

## Troubleshooting

| Symptom | Check |
|---|---|
| `listen failed: ... address already in use` | Another process holds the port. The driver retries every 5 seconds. |
| `client ... rejected: not in the ipAddresses allow-list` (level 2) | Add the master's IP address to `ipAddresses`, or empty the list. |
| `client ... rejected: maxClientConnections (N) reached` (level 2) | Raise `maxClientConnections`, or find masters that do not close their connections. |
| Master gets exception 02 | The address is not mapped for that unit id. At level 3 the map is listed with the coverage of each unit. Or set `serveUnmappedAsZero`. |
| Master times out | `strictUnitId` with a unit id that is not served; `request ignored: unit id N not served` is logged at level 2. |
| TLS handshake fails | By default the server requires a client certificate signed by a CA in `peerCertFilePath`. Set `chainValidation: false` to accept masters without one. |

Request errors are logged at level 1, naming the master, the decoded request and the exception:

```
MODBUS_SRV_1: [192.168.0.50:49812] request error: unit=1 fc=3 READ_HOLDING_REGISTERS addr=100 qty=2 -> exception 0x02 ILLEGAL DATA ADDRESS
MODBUS_SRV_1: write from 192.168.0.50:49812 to KAW2_CB1_CMD refused: commands are disabled for this connection
```
