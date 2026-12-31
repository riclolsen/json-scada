# Sparkplug B Driver (Go)

Connects {json:scada} to MQTT brokers with Eclipse Sparkplug B 3.0, on
[go-sparkplugb](https://github.com/otfabric/go-sparkplugb). It registers as protocol driver
**`SPARKPLUG-B`**. Each connection has one of three roles:

| `sparkplugRole` | Role | What it does |
|---|---|---|
| `EDGE_NODE` | Edge node | Publishes the tags of {json:scada} as the metrics of a device (or of the edge node itself), and queues the commands it receives. |
| `PRIMARY_HOST` | Primary host application | Receives the metrics of the edge nodes, publishes its `STATE`, and sends commands. |
| `APPLICATION` | Application | The same without a `STATE`: a second consumer that no edge node waits for. |

The binary is `bin/sparkplugb-client` (`bin\sparkplugb-client.exe` on Windows); the service is
`sparkplugbclient` under Supervisor and `JSON_SCADA_sparkplugbclient` on Windows.

There is no plain MQTT here. For other topics, JSON payloads or files use the
[MQTT driver](../mqtt-go/README.md). The [MQTT-SPARKPLUG-B driver](../mqtt-sparkplug/README.md) does both
jobs, and may run beside this one: see [Differences from MQTT-SPARKPLUG-B](#differences-from-mqtt-sparkplug-b).

## Running

```
sparkplugb-client [instance] [logLevel] [configFile]
```

| Argument | Default | Environment override |
|---|---|---|
| instance number | `1` | `JS_SPARKPLUGB_INSTANCE` |
| log level, 0 to 3 | `1` | `JS_SPARKPLUGB_LOGLEVEL` |
| config file | the first that exists of `../conf/json-scada.json`, `../../conf/json-scada.json`, `c:/json-scada/conf/json-scada.json` | `JS_SPARKPLUGB_CONFIG_FILE`, then `JS_CONFIG_FILE` |

At startup the driver creates the `protocolDriverInstances` document for `SPARKPLUG-B` when there is
none, exits when the instance is disabled, and loads the enabled `protocolConnections` with
`protocolDriver: "SPARKPLUG-B"` and its instance number (it exits when there are none).

Only the active node of a redundant pair connects: two clients with the same IDs would take the
session from each other. `keepProtocolRunningWhileInactive` is ignored.

Build it with `go build -ldflags="-s -w" -o ../../bin/sparkplugb-client ./cmd/sparkplugbclient`, or
`build.bat` on Windows.

## Connection configuration (`protocolConnections`)

A primary host that creates its tags:

```js
db.protocolConnections.insertOne({
  protocolDriver: 'SPARKPLUG-B',
  protocolDriverInstanceNumber: 1.0,
  protocolConnectionNumber: 3601.0,    // unique across the whole system
  name: 'SPB_HOST',
  description: 'Sparkplug B primary host',
  enabled: true,
  commandsEnabled: false,              // true lets the driver send commands
  sparkplugRole: 'PRIMARY_HOST',
  scadaHostId: 'JSON-SCADA',
  endpointURLs: ['mqtt://broker:1883'],
  topics: [],                          // empty for all the edge nodes
  autoCreateTags: true,
  clientId: 'json-scada-host',
  username: '',
  password: '',
  useSecurity: false,
  stats: null
})
```

An edge node that publishes the tags of two groups:

```js
db.protocolConnections.insertOne({
  protocolDriver: 'SPARKPLUG-B',
  protocolDriverInstanceNumber: 1.0,
  protocolConnectionNumber: 3602.0,
  name: 'SPB_EDGE',
  description: 'Sparkplug B edge node',
  enabled: true,
  commandsEnabled: false,              // true publishes the command tags and accepts commands
  sparkplugRole: 'EDGE_NODE',
  groupId: 'Plant1',
  edgeNodeId: 'JSON-SCADA',
  deviceId: 'SCADA',
  primaryHostId: '',
  publishGroup1: ['KAW2', 'KIK3'],
  endpointURLs: ['mqtt://broker:1883'],
  clientId: 'json-scada-edge',
  useSecurity: false,
  stats: null
})
```

A missing key, `null` or a value of the wrong type takes the default. For all the roles:

| Key | Default | Meaning |
|---|---|---|
| `protocolConnectionNumber` | | Number of the connection, unique across the whole system. |
| `name` | `SPARKPLUG-B-<number>` | Name of the connection, used in the log. |
| `sparkplugRole` | `""` | `EDGE_NODE`, `PRIMARY_HOST` or `APPLICATION`. Empty takes the role from the other keys: an edge node with `groupId` and `edgeNodeId`, a primary host with `scadaHostId`, an application with none. With both sets of keys it must be set. |
| `endpointURLs` | | Brokers, tried in turn: see [Sessions](#sessions). `mqtt://` or `tcp://` (port 1883), `mqtts://`, `ssl://` or `tls://` (8883), `ws://` (80), `wss://` (443), or only `host[:port]`. |
| `clientId` | `""` | MQTT client ID, unique in the broker. Empty lets the broker choose, which not every broker does. |
| `username`, `password` | `""` | Login at the broker. Credentials in the first URL that has them are used when `username` is empty. |
| `commandsEnabled` | `false` | Hosts and applications: send commands. Edge node: publish the command tags and accept commands. A new connection is saved with `false`, whatever it is sent: enable commands in a later save. |
| `stats` | | Written by the driver, see [Statistics](#statistics). |

For a primary host and an application:

| Key | Default | Meaning |
|---|---|---|
| `scadaHostId` | | Host ID of a primary host, required for it. No two hosts may have the same. Not used by an application. |
| `topics` | `[]` | What to receive, as Sparkplug topics: `spBv1.0/#`, `spBv1.0/Plant1/#`, `spBv1.0/Plant1/+/Node1/#`, `spBv1.0/Plant1/+/Node1/Device1`. Empty is everything. The message type is not a filter: the births are always needed. |
| `autoCreateTags` | `false` | Create a tag for each metric received without one, see [Creation of tags](#creation-of-tags). A connection made in the Admin UI starts with `true`. |

For an edge node:

| Key | Default | Meaning |
|---|---|---|
| `groupId`, `edgeNodeId` | | IDs of the edge node, required. No two edge nodes may have the same pair. |
| `deviceId` | `""` | ID of the device whose metrics the tags are. Empty makes them metrics of the edge node. |
| `primaryHostId` | `""` | Host ID of the primary host to wait for: the edge node publishes only while that host is online on the same broker. Empty waits for none. |
| `publishGroup1` | `[]` | Values of `group1` whose tags are published. Empty is all. |

IDs must not have `/`, `+` or `#`, and `deviceId` must not be `Node Control`.

TLS, with the keys of the other drivers:

| Key | Default | Meaning |
|---|---|---|
| `useSecurity` | `false` | Use TLS also with the plain schemes of `endpointURLs`. The keys below also count for `mqtts`, `ssl`, `tls` and `wss` without it. |
| `rootCertFilePath` | `""` | PEM file of the CA of the broker. It may hold several CAs, all trusted. Empty uses those of the system. |
| `localCertFilePath`, `privateKeyFilePath` | `""` | PEM certificate and key of the driver, for a broker that asks for one. |
| `pfxFilePath`, `passphrase` | `""` | The same in one PKCS#12 file, used instead when set. The passphrase opens this file only: an encrypted PEM key is not supported. |
| `chainValidation` | `true` | With `false` any certificate of the broker is accepted: the connection is encrypted, but not to a known broker. A connection that becomes `SPARKPLUG-B` in the Admin UI is saved with `true`, whatever it is sent: turn it off in a later save. |
| `allowTLSv10`, `allowTLSv11`, `allowTLSv12`, `allowTLSv13` | `false`, `false`, `true`, `true` | TLS versions. |
| `cipherList` | `""` | Cipher suites for TLS 1.2 and earlier, by their IANA names (`TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384`), separated by `:`, `,` or spaces. |

With a configuration the driver cannot use the connection is not started, its `status` is
`configuration error` and `lastError` tells why.

## Primary host and application

### Tag addressing (`realtimeData`)

| Field | Value |
|---|---|
| `protocolSourceConnectionNumber` | The connection's `protocolConnectionNumber`. |
| `protocolSourceCommonAddress` | `spBv1.0`. Not used. |
| `protocolSourceObjectAddress` | `spBv1.0/<group>/<edge node>/<device>/<metric>`, or `spBv1.0/<group>/<edge node>/<metric>` for a metric of the edge node itself. |
| `protocolSourceASDU` | The Sparkplug datatype, in lower case. Only used in commands. |

- A `/` in the name of a metric is written `|`: `Motor/Speed` of device `D1` is
  `spBv1.0/Plant1/Node1/D1/Motor|Speed`.
- A member of a template instance has the name of the instance and its own:
  `spBv1.0/Plant1/Node1/D1/Motor1/rpm`.
- In the same way `+` is written `^`, and `#` is written `@`. When this gives two metrics of an edge node
  or device the same address (`Motor/Speed` and `Motor|Speed`), or a device and a template of its edge
  node share one, none of them is received: their values would mix in one tag. The log and
  `stats.lastError` name the address with each birth, and the tag becomes invalid.

```json
{
  "protocolSourceConnectionNumber": 3601,
  "protocolSourceObjectAddress": "spBv1.0/Plant1/Node1/D1/Motor|Speed",
  "protocolSourceASDU": "float"
}
```

### Creation of tags

With `autoCreateTags` every metric received that has no tag gets one, named
`SPB:<connection>:<address without spBv1.0/>`. The properties of the metric in its birth fill the
tag: `description`, `ungroupedDescription`, `engUnit` (the unit), `group1`, `group2` and `group3`.
Without them `group1` is the name of the connection, `group2` the group ID, and `group3` the edge
node and device. Only tags that do not exist are created; those that exist are never changed. The
`bdSeq` and `Node Control/...` metrics get no tag.

### Values

| Datatype | Tag type | Value |
|---|---|---|
| `Boolean` | `digital` | 0 or 1. |
| `Int8` to `Int64`, `UInt8` to `UInt64`, `Float`, `Double` | `analog` | The number. Above 2^53 it is rounded; `sourceDataUpdate.valueStringAtSource` has every digit. |
| `DateTime` | `analog` | Milliseconds since 1970, with the text in `sourceDataUpdate.valueStringAtSource`. |
| `String`, `Text`, `UUID` | `string` | The text. |
| `Bytes`, `File` | `string` | Base64. |
| arrays, `DataSet`, `PropertySet` | `json` | JSON. The rows of a data set are objects with the names of the columns. |
| `Template` | | One tag for each member of an instance. Definitions are not stored. |

- The time is that of the metric. `timeTagAtSourceOk` is `false` for a metric without one, or with the
  property `timestampGood` false.
- A value is invalid with the property `Quality` (or `quality`) other than 192, with `good` false,
  when it is null and when it is `NaN` or infinite. A null value keeps the last one.
- `sourceDataUpdate.valueJsonAtSource` has the whole metric, with its properties.
- An historical metric (`is_historical`) goes to the historian with its own time and does not replace
  the live value. A transient one (`is_transient`) does not go to the historian.
- The cause of transmission is 20 for births and 3 for data.
- The driver does not apply `kconv1`/`kconv2` to supervised tags; the data processor does.

A tag is made invalid when its edge node or device dies, when the broker is lost, when a new birth no
longer has its metric, and when its edge node does not answer within 10 seconds of a connection.

When it connects, the driver asks the edge nodes of its tags for their births, and again when it
receives something the last birth does not explain (a gap in the sequence, an unknown alias). It asks
an edge node at most every 30 seconds; the library has its own limits. An edge node without tags that
does not wait for this host is discovered with its next message. New and changed tags are found
within a minute.

The edge nodes that the enabled `SPARKPLUG-B` and `MQTT-SPARKPLUG-B` connections of this system
publish are not received, which would duplicate their tags. To receive one, name it in `topics`
(`spBv1.0/Plant1/+/JSON-SCADA/#`).

### Commands

A `commandsQueue` document for the connection is sent as an NCMD, or as a DCMD when the address has a
device. The address is that of the metric. Commands run one at a time in arrival order.

- The datatype is `protocolSourceASDU`, or that of the birth when it is empty. `value` is sent for
  numbers and booleans, `valueString` for `String`, `Text` and `UUID`. The value is sent as it is in
  the queue, without `kconv1`/`kconv2`. A value outside the range of the datatype is refused, and so is
  a fraction for an integer.
- The metric must be in the last birth of an online edge node or device. Only
  `Node Control/Rebirth` may be sent to one that was not seen.
- A command to an address that two metrics have is refused. The name of the birth, with its slashes,
  tells them apart: `spBv1.0/Plant1/Node1/D1/Motor/Speed`. Nothing tells apart a metric of a device from
  a template member of its edge node with the same address: that command is refused.
- `spBv1.0/Plant1/Node1/Node Control/Reboot` is an NCMD. When the edge node has a device called
  `Node Control` that address is refused: use
  `spBv1.0/Plant1/NCMD/Node1/Node Control/Reboot` or the form with `DCMD`.
- A command is executed at most once. The driver marks it `delivered` in one atomic update before
  anything else, and leaves alone a command already delivered, acknowledged or cancelled. A command
  older than 10 seconds is refused.
- Sparkplug has no answer to a command. It is acknowledged with
  `Sent. Sparkplug B has no confirmation of commands` once the MQTT client has sent it: only the
  value the edge node publishes afterwards tells whether it was executed.

## Edge node

### What is published

The edge node publishes the tags of types `digital` (as `Boolean`), `analog` (as `Double`) and
`string` (as `String`) with a positive `_id`, those of `publishGroup1` if set, except the tags of the
connection itself. Command tags are only published with `commandsEnabled`. `json` tags are not
published.

- The name of the metric is `tag`, and its alias is `_id`. A tag whose `_id` is not an integer has no
  alias.
- Births have for each tag the properties `description`, `isCommand` (command tags), `good`,
  `Quality` and `timestampGood`. Data messages have only the alias, the value and the last three.
- `Quality` is 192 for a valid tag. For an invalid one it is 500 (stale) when its source told that
  the value is not topical or blocked, and 0 otherwise.
- The timestamp is `timeTagAtSource`, or `timeTag` with `timestampGood` false for a tag without one.
- Event tags (`isEvent`) are `false` in the births: only their changes count.

The changes come from a MongoDB change stream and are sent every 100 ms, each one and in order, when
the value, the quality or the source time changed. Up to 100000 wait for a slow broker, then only
the latest of each tag. **Nothing is stored while there is no broker**: the next birth has the
current values, and the changes in between are not sent.

A tag that is created, renamed, deleted or described anew needs a new birth, which is published at
most every 30 seconds. All the tags are in one message: with thousands of tags raise the message
limits of the broker (the driver logs the size of a birth above 256 KiB, and every host must take it
too).

The edge node also has the metrics `Properties/sw_version` and `Properties/hw_version`. Its `bdSeq` is
kept in the document of the driver instance, for both nodes of a redundant pair.

### Commands received

`Node Control/Rebirth` is always answered, at most once a second. With `commandsEnabled` the edge node
also accepts `Node Control/Reboot` (it connects again; nothing else restarts), `Node Control/Next
Server` when `endpointURLs` has more than one, and the commands to the command tags, by name or alias.

A command is for the tag that had its name or alias in the last birth when it arrived. A tag created,
renamed or changed to another type takes commands only after the next birth. A command not handled
within 10 seconds is dropped, and `timeTag` in `commandsQueue` is the time it arrived, so that the
driver that executes it counts its age from there.

A command to a tag is inserted in `commandsQueue` for the connection the tag belongs to. The value is
converted with the factors of the command tag: value * `kconv1` + `kconv2`, and `kconv1` = -1 inverts a
digital one. It is refused, with a line in the log and a security event, when the tag is not a
published command, is disabled or blocked by the operator, or when the value is null or does not fit
the type. Sparkplug has no way to tell the sender.

## Sessions

A host or an application loads its tags, and the edge nodes this system publishes, before it connects;
while that fails it tries again every 5 seconds, with the error in `stats.lastError`.

The driver connects to the first of `endpointURLs`. After a failure to connect it tries the next one
at once, and all of them again after 1 second, doubling to 30. A session that was working and is lost
is first tried again at the same broker.

An edge node with a `primaryHostId` stays connected and silent, with `status`
`waiting for primary host`, until the host is online. When the host goes offline it publishes its
death and moves to the next broker. With more than one broker it waits 30 seconds on each of them.

Hosts and applications use one broker at a time. To receive from edge nodes on several brokers, use a
connection for each one.

## Statistics

| Field | Meaning |
|---|---|
| `status` | `connecting`, `connected`, `waiting for primary host`, `disconnected`, `stopped` or `configuration error`. `stats.isConnected` is `true` while the broker is connected. |
| `role` | The role in use. |
| `address` | Broker in use, or being tried. |
| `tags` | Tags of the connection, or tags published by an edge node. |
| `edgeNodes`, `devices` | Edge nodes and devices online, for a host or an application. |
| `sessions` | Connections made. |
| `births`, `deaths`, `data` | Messages of each kind received, or published by an edge node. |
| `metrics` | Values in them. |
| `rebirths` | Births asked for: by this driver, or of this edge node. |
| `commands` | Commands sent, or received and queued. |
| `errors`, `lastError` | Failures, and the text of the last one. |
| `scanRevision`, `scanOff`, `suppressedPoints`, `busiestPoints` | See [Suppressed points](#suppressed-points). Not for an edge node. |

## Suppressed points

As a host or an application the driver limits the traffic of the points listed in the
`pointSuppressions` collection, written by the alarm analytics service for chattering points or by an
operator who shelves a point. A change passes at once if none was sent in the last interval of the
point. Otherwise the newest value is held and written when the interval ends. Historical values are
not limited, and a point that becomes invalid is written at once.

With the scan of a point off the driver writes no value of it, and marks it as invalid, not topical
and blocked. When the scan is on again its last value received is written. See the
[alarm analytics service](../alarm-analytics/README.md).

## Security events

Whoever may publish in the broker may pass for an edge node, or send commands to one: Sparkplug
relies on the access control of the broker. Use TLS, a login for each client, and rules that let an
edge node publish only under its own IDs and only the host publish NCMD and DCMD messages. The driver
reports what it sees to the `secEvents` collection (see the [database schema](../../docs/schema.md))
with `protocol: "sparkplug-b"`:

| Kind | When |
|---|---|
| `tls.cert_rejected` | The certificate of the broker, or that of the driver, was refused. |
| `auth.failed` | The broker refused the login of the driver. |
| `cmd.rejected` | A command refused, sent or received: wrong value, blocked or disabled tag, commands disabled. |
| `cmd.object_unknown` | A command to a metric or tag that does not exist. |
| `cmd.stale_time` | A command older than its expiry: not sent, or not queued by an edge node. |
| `cmd.unnecessary` | A command to the value the supervised tag already had (the command still goes on). |
| `flood.controls` | More than 10 commands of the connection within 10 seconds. |
| `proto.bad_response` | A malformed message. |
| `proto.txn_mismatch` | A message out of sequence, or the death certificate of another session. |

Refused commands are reported one by one; the conditions of the broker and the messages once every 10
minutes, with the number of occurrences in `count`.

## Differences from MQTT-SPARKPLUG-B

The keys of the connection have the same names, and the addresses the same format, so that tags of the
[MQTT-SPARKPLUG-B driver](../mqtt-sparkplug/README.md) can be moved here by changing their
`protocolSourceConnectionNumber`. A connection can be moved by changing its `protocolDriver`, except
for:

- **One role for each connection.** A connection of that driver with `scadaHostId` and
  `groupId`/`edgeNodeId` becomes two, with different `clientId`.
- **No plain MQTT.** `topicsAsFiles`, `topicsScripted` and `publishTopicRoot` are ignored, and so are the
  entries of `topics` outside `spBv1.0`. Use a second connection, of the [MQTT driver](../mqtt-go/README.md).
- `cipherList` has IANA names, not those of OpenSSL.
- Only Sparkplug B 3.0 `STATE` messages (`spBv1.0/STATE/<host>`, JSON) are published and understood, not
  the ones of version 2.2.
- Compressed payloads are not published.
- The address of a member of a nested template has all the names in its path.

## Testing

`go test ./...` runs the roles against each other through an MQTT broker inside the test: births,
data, deaths, commands, rebirths, filters, a foreign edge node with templates and data sets, the
primary host rules with two brokers, loss of the broker and TLS.
