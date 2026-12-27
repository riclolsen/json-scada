# BACnet/IP Client Driver (Go)

Reads BACnet devices (building controllers, HVAC units, meters, gateways) over BACnet/IP,
creates the {json:scada} tags of the objects each device lists, keeps them updated by
change-of-value (COV) notifications and polling, and writes the commands from `commandsQueue`
to the devices. It registers as protocol driver **`BACNET`**.

The binary is `bin/bacnet-client` (`bin\bacnet-client.exe` on Windows); the service is
`bacnetclient` under Supervisor and `JSON_SCADA_bacnetclient` on Windows. The protocol is
[go-bacnet](https://github.com/otfabric/go-bacnet).

Supported: BACnet/IP over IPv4 (Annex J), devices behind BACnet routers (MS/TP and others),
foreign device registration with a BBMD. Not supported: BACnet/SC, BACnet/IPv6, a direct MS/TP
serial port, intrinsic alarms and events, trend logs, schedules, and serving {json:scada} data to
BACnet clients.

## Running

```
bacnet-client [instance] [logLevel] [configFile]
```

| Argument | Default | Environment override |
|---|---|---|
| instance number | `1` | `JS_BACNET_INSTANCE` |
| log level, 0 to 3 | `1` | `JS_BACNET_LOGLEVEL` |
| config file | the first that exists of `../conf/json-scada.json`, `../../conf/json-scada.json`, `c:/json-scada/conf/json-scada.json` | `JS_BACNET_CONFIG_FILE`, then `JS_CONFIG_FILE` |

At startup the driver creates the `protocolDriverInstances` document for `BACNET` when there is
none, exits when the instance is disabled, and loads the enabled `protocolConnections` with
`protocolDriver: "BACNET"` and its instance number (it exits when there are none).

Build it with `go build -ldflags="-s -w" -o ../../bin/bacnet-client ./cmd/bacnetclient`, or
`build.bat` on Windows.

## Connection configuration (`protocolConnections`)

One connection is one UDP socket and serves any number of devices.

```js
db.protocolConnections.insertOne({
  protocolDriver: 'BACNET',
  protocolDriverInstanceNumber: 1.0,
  protocolConnectionNumber: 3301.0,    // unique across the whole system
  name: 'BUILDING1',
  description: 'HVAC controllers',
  enabled: true,
  commandsEnabled: true,

  ipAddresses: [],                     // empty: discovery by broadcast
  deviceInstances: [],                 // empty: every device found
  bbmdAddress: '',
  bbmdTtl: 60.0,
  ipAddressLocalBind: '',
  networkInterface: '',

  timeoutMs: 3000.0,
  maxRetries: 2.0,
  pollingInterval: 5000.0,
  giInterval: 300.0,

  useCov: true,
  covLifetime: 300.0,
  covConfirmed: false,

  commandPriority: 8.0,
  priorityCheckInterval: 60.0,

  autoCreateTags: true,
  autoCreateCommandTags: true,
  objectTypes: [],                     // empty: the default types

  keepProtocolRunningWhileInactive: false,
  peerIdentification: true,
  stats: null
})
```

Every key is optional except `protocolDriver`, `protocolDriverInstanceNumber`,
`protocolConnectionNumber` and `enabled`. A missing key, `null` or a value of the wrong type
takes the default; numbers outside the range are moved to its nearest end.

| Key | Default | Meaning |
|---|---|---|
| `protocolConnectionNumber` | | Number of the connection, unique across the whole system. |
| `name` | `BACNET-<number>` | Name of the connection, first part of the automatic tag names. |
| `commandsEnabled` | `true` | With `false` commands are ignored and the driver cannot write to any device. |
| `ipAddresses` | `[]` | Devices to connect to. Empty finds them by broadcast. See [Finding devices](#finding-devices). |
| `deviceInstances` | `[]` | Device instance numbers served, 0 to 4194302. Empty serves every device found. |
| `bbmdAddress` | `""` | `ip[:port]` of a BBMD to register with as a foreign device. |
| `bbmdTtl` | `60` | Time to live of that registration in seconds, 10 to 65535; it is renewed before it ends. |
| `ipAddressLocalBind` | `""` | Local `ip[:port]`. Empty binds every interface: port 47808 for broadcast discovery, else a free port. The port given is also the one broadcasts are sent to. |
| `networkInterface` | `""` | Name of the interface (e.g. `eth0`) whose broadcast address is used. Set it on hosts with several networks. |
| `timeoutMs` | `3000` | Time to wait for each answer, 100 to 60000. |
| `maxRetries` | `2` | Retries of a read that timed out, 0 to 10. Writes are never sent twice. |
| `pollingInterval` | `5000` | Period, in milliseconds, of the reads of what COV does not cover. At least 100. |
| `giInterval` | `300` | Period, in seconds, of the integrity cycle (every value read and published), 5 to 86400. |
| `useCov` | `true` | Subscribe to change-of-value notifications of the present values that have tags. |
| `covLifetime` | `300` | Lifetime of a subscription in seconds, 10 to 86400; it is renewed before it ends. |
| `covConfirmed` | `false` | Ask for confirmed notifications, which the device repeats until they are acknowledged. |
| `commandPriority` | `8` | Priority, 1 (highest) to 16, of commands whose address has none. `0` writes without a priority. |
| `priorityCheckInterval` | `60` | Period, in seconds, of the reads of the priority arrays that detect [writes by other hosts](#writes-by-other-hosts), 10 to 86400. `0` does not read them. |
| `autoCreateTags` | `false` | Create the tags of the objects found, see [Automatic tag creation](#automatic-tag-creation). The Admin UI turns it on for new connections. |
| `autoCreateCommandTags` | `true` | With `autoCreateTags`, also create command tags for the objects that take commands. |
| `objectTypes` | `[]` | Object types that get tags, by name, alias or number. Empty uses the [default types](#automatic-tag-creation). Tags that exist are read whatever this list says. |
| `keepProtocolRunningWhileInactive` | `false` | Keep acquiring data on a redundant node that is not the active one. |
| `peerIdentification` | `true` | Read the identity of the devices, see [Peer identification](#peer-identification). |
| `stats` | | Written by the driver, see [Statistics](#statistics). The identity stored there is compared with the current one at start. |

When every entry of `ipAddresses` or `deviceInstances` is invalid the connection is not started,
and its `status` is `configuration error`.

## Finding devices

- **By broadcast** (`ipAddresses` and `bbmdAddress` empty): the driver sends a Who-Is on the local
  subnet at start and every `giInterval` seconds, and serves the devices that answer. The host's
  UDP port 47808 must be free and open in the firewall, since devices answer to it.
- **Through a BBMD** (`bbmdAddress`): the driver registers as a foreign device and the BBMD
  distributes its Who-Is to the other subnets. Use it when the devices are not in the subnet of
  the host, or inside a Docker bridge network, which broadcasts do not cross.
- **By address** (`ipAddresses`): no broadcast is sent. Each entry is one of
  - `192.168.1.20` or `192.168.1.20:47809`, a device on BACnet/IP;
  - `5:0c@192.168.1.10`, the device with MAC address `0c` (hexadecimal) on BACnet network 5,
    behind the BACnet router 192.168.1.10. An MS/TP MAC address has one octet.

A device that does not answer is looked for again after 5 seconds, backing off to 60. A device
that stops answering is looked for again after about a second, so one that comes back with another
address is found. Tags of a device that is not found are marked invalid.

Two connections, or the driver and another BACnet program on the host, cannot bind the same
address and port. With several broadcast connections give each its own `ipAddressLocalBind`.

## Tag addressing (`realtimeData`)

| Field | Value |
|---|---|
| `protocolSourceConnectionNumber` | The connection's `protocolConnectionNumber`. |
| `protocolSourceCommonAddress` | The device instance number. |
| `protocolSourceObjectAddress` | `<type>:<instance>[/<property>][[<index>]][@<priority>]`, see below. |
| `protocolSourceASDU` | Data type a command is written with, see [Commands](#commands); informative in supervised tags. |

Without a property the address is the present value:

- `analog-input:1` is the present value of analog input 1;
- `analog-value:3/high-limit` is another property of an object;
- `multi-state-value:3/state-text[2]` is an element of an array property;
- `device:1001/system-status` is a property of the device object;
- `analog-output:7@10` is, in a command, the present value written with priority 10.

Types and properties are the standard names, in lower case with hyphens, or their numbers
(`2:3/85`). These aliases are accepted for the types: `AI`, `AO`, `AV`, `BI`, `BO`, `BV`,
`MI`/`MSI`, `MO`/`MSO`, `MV`/`MSV`, `DEV`, `ACC`, `LAV`, `IV`, `PIV` and `CSV`.

A tag whose object or property the device does not have stays invalid and is reported once
(`access.object_nonexistent`).

## Values

- Numbers are published as they are. A `real` keeps its shortest decimal form (21.3, not
  21.299999237). `NaN` is invalid.
- Binary objects publish 0 or 1.
- Multi-state objects publish the state number, and its `state-text` in
  `sourceDataUpdate.valueStringAtSource`.
- Bit strings publish the number, and the bits (`0100`) in `sourceDataUpdate.valueStringAtSource`.
  Both are numeric (`analog`) tags, whose `valueString` the data processor makes from the value and
  the unit (`"2 "`), so it does not show the state text or the bits.
- Dates and times are strings, `2026-12-21` and `14:30:00.00`, with `*` for an unspecified part.
- Constructed properties (lists, schedules) are published as JSON text in `valueString`.
- The status flags of the object set the quality: `fault` gives `invalidAtSource`, `overridden`
  `substitutedAtSource` and `out-of-service` `blockedAtSource`.
- The driver does not apply `kconv1`/`kconv2`; the data processor does.

A value that cannot be read keeps the last one and is marked invalid. The cause of transmission is
20 for integrity reads and 3 for polls and notifications.

## Reading

Each device has its own session, so a slow or absent one does not hold back the others. When it
starts, and then every `giInterval` seconds, the driver reads all its tags. Between those cycles:

- present values are updated by COV notifications, when `useCov` is on and the device accepts the
  subscription. Objects it refuses are polled, and subscribed again every 10 minutes. A device that
  does not support COV is only polled;
- everything else is read every `pollingInterval` milliseconds, only while it has tags.

Reads use ReadPropertyMultiple, or ReadProperty with a device that does not support it: one that
rejects it, or leaves it unanswered twice while answering a plain read. A device quiet for 10
seconds is checked with a small read. After it stops answering its tags are marked invalid, and the
session is tried again after 1 second, doubling to 30.

## Automatic tag creation

With `autoCreateTags` the driver reads the object list of each device and creates a tag for the
present value of every object of the wanted types. It looks again on an integrity cycle when the
device's `database-revision` has changed. Existing tags are matched by device and address, so a
renamed tag is not created again. On a redundant pair only the active node creates tags.

The default types are analog, binary and multi-state inputs, outputs and values; loop, accumulator
and pulse converter; the bit string, character string, date, datetime, integer, large analog,
positive integer and time values; lighting and binary lighting outputs. List others in
`objectTypes`.

| Field | Value |
|---|---|
| `tag` | `<connection name>;<device>;<address>`, e.g. `BUILDING1;1001;analog-input:1` (a suffix `~2`, `~3`, ... when another tag has the name). |
| `_id` | The next free key in the connection's range (`protocolConnectionNumber` × 1,000,000). |
| `type` | `digital` for binary objects, `string` for text, dates and times, else `analog`. |
| `description`, `ungroupedDescription` | `<connection>~<device name>~<object name>`, and the object name. |
| `group1`, `group2`, `group3` | Connection name, device name, object type. |
| `unit` | The object's engineering units. |
| `stateTextTrue`, `stateTextFalse` | The `active-text` and `inactive-text` of binary objects. |
| `notes` | The object's description. |
| `invalidDetectTimeout` | The larger of 60000 and 2.5 × `giInterval`, in seconds. |

With `autoCreateCommandTags` an output or value object of the analog, binary, multi-state,
character string, integer, large analog, positive integer or lighting types also gets a command
tag `<tag>;cmd`, linked to the supervised one (`supervisedOfCommand` / `commandOfSupervised`).
Whether the device accepts the write is only known when a command is sent.

## Commands

A `commandsQueue` document for the connection is written with WriteProperty when the node is
active and the device is online. Commands to a device run one at a time in arrival order.
Expiry (10 seconds), the active node and the device are checked again just before the write.

`protocolSourceASDU` is the data type written:

| `protocolSourceASDU` | Writes |
|---|---|
| empty or `auto` | The type of the object: `real` for analog, `enumerated` for binary, `unsigned` for multi-state, and so on. |
| `real`, `double` | A floating point number. |
| `unsigned`, `signed` (or `integer`), `enumerated` | A whole number. |
| `boolean` | False for 0, true otherwise. |
| `characterstring` (or `string`) | The text of `valueString`. |
| `null` | Null: releases the value written before at the same priority. The command's value is ignored. |

**Priorities.** Outputs, and many value objects, have 16 priority levels. The value with the lowest
number wins and stays until it is released. Agree with the owner of the building automation system
on the level used by {json:scada} (`commandPriority`, 8 is "manual operator" in the standard). To
give control back, add a second command tag for the same object with ASDU `null` and the same
priority. Properties other than the present value are written without a priority.

After the write the value is read back and published at once. A binary object only takes 0 or 1. A
write is sent once: with no answer, the command may or may not have been executed.

The command is acknowledged `OK`, or with the failure: `device error: <class>, <code>` (for example
`write-access-denied`), `device N offline`, `device N not found`, `command expired`,
`no confirmation from the device, the command may have been executed`, or the reason the address
or value was refused.

## File transfer

With `fileTransfer.enabled` on a connection, the Files page of the Admin UI lists, retrieves and
sends the content of the File objects of its devices. Settings and storage are described in the
[database schema](../../docs/schema.md#file-transfer).

- BACnet has no folders: each online device is one, named by its device instance, and holds its
  File objects under their object names (a `/` becomes `_`). Set `directories` to the device
  instances for automatic retrieval, or set `recursive: true` in the database to scan them all.
- Only stream access files are transferred, with `AtomicReadFile` and `AtomicWriteFile`. The block
  size follows the APDU size of the device.
- There is no service to create or delete a file: `allowDelete` has no effect, and sending
  (`allowSend`) replaces the content of the File object with the same name.
- A content shorter than the present one is first cut by writing `File_Size`. This is a property
  write, so it also needs `commandsEnabled`; a device that refuses it keeps the file unchanged.
- The record of a file takes `Modification_Date` as the local time of the driver's host.
- A transfer does not stop commands.

## Statistics

| Field | Meaning |
|---|---|
| `status` | `connecting`, `connected` (a device online), `disconnected`, `stopped` or `configuration error`. `stats.isConnected` is `true` while connected. |
| `localAddress` | Address and port of the socket. |
| `devices`, `devicesOnline` | Devices found, and those answering. |
| `covSubscriptions`, `covNotifications` | Active subscriptions and notifications received. |
| `reads`, `writes` | Read requests and writes that succeeded. |
| `errors`, `timeouts`, `exceptions`, `lastError` | Failed requests, requests without an answer, requests the device refused, text of the last failure. |
| `giCount`, `discoveries` | Integrity cycles and device searches run. |
| `peerIdentity` | Identity of the devices, when `peerIdentification` is on. |
| `scanRevision`, `scanOff`, `suppressedPoints`, `busiestPoints` | See [Suppressed points](#suppressed-points). |

## Suppressed points

The driver limits the traffic of the points listed in the `pointSuppressions` collection, written by the alarm analytics service for chattering points or by an operator who shelves a point. A change passes at once if none was sent in the last interval of the point. Otherwise the newest value is held and written when the interval ends, so the final state always arrives, at most one interval late, with its own source time. The changes in between are counted and discarded.

- Every entry has an end time that the driver applies by itself. If the entries cannot be read, the driver keeps the ones it has until they end.
- The entries are read when the `scanRevision` field of the driver instance changes, when the node becomes active, and once a minute in case a change was not announced.
- Values held when the link is lost are discarded: they must not make the points valid again.
- `stats.scanRevision` is the revision in use, and `stats.scanOff` tells that the driver can set a scan off. `stats.suppressedPoints`, only present when there are suppressed points, has the `pointKey`, the `changes` received, the values `discarded` and the start of the counting (`since`) of each one. `stats.busiestPoints` has up to ten points of the connection with the most `writes` in the last full minute, and their `changes`. Points below 6 writes per minute are not listed.

**Scan off.** A person can set the scan of a point off for a limited time. The driver then writes no value of it, and marks it as invalid, not topical and blocked. The tag and its address stay, so `autoCreateTags` creates no second tag. This survives a restart of the driver and a takeover by the other node. It is neither read nor subscribed. At the end the driver reads and subscribes it again.

## Peer identification

With `peerIdentification` on (the default) the driver reads the device object when a session
starts, and records the identity of up to 200 devices in `stats.peerIdentity`. `keys` holds what is
compared: the identification of each device (`device:N`) and its MAC address (`mac:N`, when the
device is in the subnet of the host). Changes are reported as security events, also across a driver
restart. `systemStatus` is the BACnet number (0 is operational).

```json
{
  "collectedAt": "2026-12-21T12:00:00Z",
  "deviceCount": 1,
  "devices": [
    {
      "deviceInstance": 1001,
      "address": "192.168.1.20:47808",
      "name": "AHU-1",
      "vendorName": "Acme",
      "vendorId": 999,
      "modelName": "AC-100",
      "firmwareRevision": "2.1",
      "softwareVersion": "1.0.3",
      "serialNumber": "A-0001",
      "protocolRevision": 22,
      "location": "Roof",
      "description": "Air handling unit",
      "systemStatus": 0,
      "mac": "00:1a:2b:3c:4d:5e"
    }
  ],
  "keys": [
    { "k": "device:1001", "v": "Acme | 999 | AC-100 | 2.1 | 1.0.3 | A-0001 | 22" },
    { "k": "mac:1001", "v": "00:1a:2b:3c:4d:5e" }
  ]
}
```

## Security events

BACnet/IP has no authentication or encryption: any host that reaches UDP port 47808 can read and
write the devices. Keep the devices on a separate network. The driver reports what it sees to the
`secEvents` collection (see `docs/schema.md`) with `protocol: "bacnet"`:

| Kind | When |
|---|---|
| `peer.identified`, `peer.identity_changed`, `peer.mac_changed` | First identification of a device, and changes of it. |
| `peer.address_changed` | A device instance answers from another address. |
| `peer.duplicate_id` | Two devices answer with the same instance number. |
| `access.object_nonexistent` | The device does not have the object or property of a configured tag. |
| `cmd.object_unknown` | A command to an address that does not parse, or to an object the device does not have. |
| `cmd.rejected` | A command refused by the driver or by the device. |
| `cmd.stale_time` | A command older than its expiry: not executed. |
| `cmd.unnecessary` | A command to the value the supervised tag already had (the command is still sent). |
| `cmd.overwritten`, `cmd.foreign_write` | Another host changed a point, see [Writes by other hosts](#writes-by-other-hosts). |
| `flood.controls` | More than 10 commands of the connection within 10 seconds. |
| `conn.registration_failed` | The BBMD refused the registration (`value` tells how it failed), or did not answer and none is valid. |
| `conn.registration_lost`, `conn.registration_restored` | The registration ended without a renewal; the driver is registered again after a reported failure. |
| `proto.bad_frame` | A malformed frame. |
| `proto.txn_mismatch` | An answer of another type than the pending request. |
| `proto.peer_mismatch` | An answer from another address than the request went to, or a message only the BBMD sends from a host that is not the BBMD. |
| `proto.unsolicited_response` | More than 20 answers to no pending request within a minute, for each device known. Late answers look the same, hence the limit; the library does not tell the sender. |

A repeating condition is reported once every 10 minutes, with the number of occurrences in
`count`.

### Writes by other hosts

BACnet does not tell who wrote a value. Every `priorityCheckInterval`, on each integrity cycle and
after each command, the driver reads the Priority_Array of the outputs and commandable values that
have a present value tag, and compares it with the one before:

- `cmd.overwritten` (warning): the value this driver wrote was replaced or released at its own
  priority. A device that restarts so quickly that the driver does not miss it loses the values
  written, which looks like a release.
- `cmd.foreign_write` (notice): a value was written, changed or released at another priority from 1
  to `commandPriority`, those that win over this driver's commands. It can be an operator of the
  building automation system or a program of the device. Priority 6 is left out: the device writes
  it to keep minimum on and off times.

`previous` and `value` are the values at that priority (`null` when none), `fields.priority` is the
priority. Not detected: writes at lower priorities, writes undone between two reads, objects
without a Priority_Array, and what changed while the driver was stopped, the device offline or the
node inactive. Another {json:scada} connection that commands the same device is another host too.

## Testing

`go test ./...` runs the driver against an in-process BACnet/IP device on loopback ports:
discovery by address, automatic tags, COV and polling, fallbacks for devices without
ReadPropertyMultiple or COV, commands and refused commands, loss and return of a device, writes by
another client, a BBMD that refuses the registration, and other security events. Broadcast discovery, a BBMD and routed devices need a real network and are not
covered: the go-bacnet `examples/server` program in containers on a Docker network can stand in for
devices that answer broadcasts.
