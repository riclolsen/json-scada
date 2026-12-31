# MQTT Driver (Go)

Connects {json:scada} to MQTT brokers (MQTT 3.1.1). It registers as protocol driver **`MQTT`** and

- takes values from the messages of topics: plain values, JSON, properties of a JSON payload by
  JSONPath, or whatever a script extracts;
- takes the values of OPC UA PubSub messages, in JSON and in binary (UADP), and publishes the tags the
  same way;
- creates tags for them;
- stores messages, such as images, as files in MongoDB GridFS;
- publishes the tags of {json:scada} below a topic root;
- sends commands as messages.

The binary is `bin/mqtt-client` (`bin\mqtt-client.exe` on Windows); the service is `mqttclient` under
Supervisor and `JSON_SCADA_mqttclient` on Windows.

There is no Sparkplug B here: use the [SPARKPLUG-B driver](../sparkplugb-go/README.md). Both drivers may run
beside the deprecated [MQTT-SPARKPLUG-B driver](../mqtt-sparkplug/README.md), which does both jobs: see
[Moving from MQTT-SPARKPLUG-B](#moving-from-mqtt-sparkplug-b).

## Running

```
mqtt-client [instance] [logLevel] [configFile]
```

| Argument | Default | Environment override |
|---|---|---|
| instance number | `1` | `JS_MQTT_INSTANCE` |
| log level, 0 to 3 | `1` | `JS_MQTT_LOGLEVEL` |
| config file | the first that exists of `../conf/json-scada.json`, `../../conf/json-scada.json`, `c:/json-scada/conf/json-scada.json` | `JS_MQTT_CONFIG_FILE`, then `JS_CONFIG_FILE` |

At startup the driver creates the `protocolDriverInstances` document for `MQTT` when there is none, exits
when the instance is disabled, and loads the enabled `protocolConnections` with
`protocolDriver: "MQTT"` and its instance number (it exits when there are none). An instance may have
several connections. Changes to a connection need a restart of the driver.

Only the active node of a redundant pair connects: two clients with the same ID would take the session
from each other. `keepProtocolRunningWhileInactive` is ignored.

Build it with `go build -ldflags="-s -w" -o ../../bin/mqtt-client ./cmd/mqttclient`, or `build.bat` on
Windows.

## Connection configuration (`protocolConnections`)

```js
db.protocolConnections.insertOne({
  protocolDriver: 'MQTT',
  protocolDriverInstanceNumber: 1.0,
  protocolConnectionNumber: 3701.0,    // unique across the whole system
  name: 'MQTT_PLANT1',
  description: 'MQTT broker of plant 1',
  enabled: true,
  commandsEnabled: false,              // true lets the driver send commands
  autoCreateTags: true,
  endpointURLs: ['mqtt://broker:1883'],
  topics: ['plant1/meters/#', 'plant1/+/state/$.motor.speed'],
  topicsAsFiles: ['plant1/cameras/+'],
  topicsScripted: [],
  topicsPubSub: ['opcua/uadp/#'],
  publishTopicRoot: '',                // a topic, to publish the tags below it
  clientId: 'json-scada-plant1',
  username: '',
  password: '',
  useSecurity: false,
  stats: null
})
```

A missing key, `null` or a value of the wrong type takes the default.

| Key | Default | Meaning |
|---|---|---|
| `protocolConnectionNumber` | | Number of the connection, unique across the whole system. |
| `name` | `MQTT-<number>` | Name of the connection, used in the log. |
| `endpointURLs` | | Brokers, tried in turn: see [Sessions](#sessions). `mqtt://` or `tcp://` (port 1883), `mqtts://`, `ssl://` or `tls://` (8883), `ws://` (80), `wss://` (443), or only `host[:port]`. |
| `clientId` | `""` | MQTT client ID, unique in the broker. Empty lets the broker choose, which not every broker does. |
| `username`, `password` | `""` | Login at the broker. Credentials in the first URL that has them are used when `username` is empty. |
| `topics` | `[]` | Topics whose values are taken, with `+` and `#`, and a JSONPath after them if wanted: see [Values](#values). |
| `topicsAsFiles` | `[]` | Topics whose messages are stored as [files](#files). |
| `topicsScripted` | `[]` | `{topic, script}` objects: topics handled by a [script](#scripts). |
| `publishTopicRoot` | `""` | Topic below which the [tags are published](#publishing-tags). Empty publishes nothing. |
| `topicsPubSub` | `[]` | Topics of [OPC UA PubSub](#opc-ua-pubsub) messages, JSON or UADP, and of their metadata. |
| `pubSubFieldPositions` | `false` | Give the fields of UADP messages their position (1, 2, ...) as name. |
| `pubSubTopicPrefix`, `pubSubPublisherId`, `pubSubEncoding`, `pubSubPublishingInterval`, `pubSubKeyFrameInterval`, `pubSubGroup1` | | See [Publishing as OPC UA PubSub](#publishing-as-opc-ua-pubsub). |
| `autoCreateTags` | `false` | Create a tag for each value received without one, see [Creation of tags](#creation-of-tags). A connection made in the Admin UI starts with `true`. |
| `commandsEnabled` | `false` | Send [commands](#commands). A new connection is saved with `false`, whatever it is sent: enable commands in a later save. |
| `stats` | | Written by the driver, see [Statistics](#statistics). |

TLS, with the keys of the other drivers:

| Key | Default | Meaning |
|---|---|---|
| `useSecurity` | `false` | Use TLS also with the plain schemes of `endpointURLs`. The keys below also count for `mqtts`, `ssl`, `tls` and `wss` without it. |
| `rootCertFilePath` | `""` | PEM file of the CA of the broker. It may hold several CAs, all trusted. Empty uses those of the system. |
| `localCertFilePath`, `privateKeyFilePath` | `""` | PEM certificate and key of the driver, for a broker that asks for one. |
| `pfxFilePath`, `passphrase` | `""` | The same in one PKCS#12 file, used instead when set. The passphrase opens this file only: an encrypted PEM key is not supported. |
| `chainValidation` | `true` | With `false` any certificate of the broker is accepted: the connection is encrypted, but not to a known broker. A connection that becomes `MQTT` in the Admin UI is saved with `true`, whatever it is sent: turn it off in a later save. |
| `allowTLSv10`, `allowTLSv11`, `allowTLSv12`, `allowTLSv13` | `false`, `false`, `true`, `true` | TLS versions. |
| `cipherList` | `""` | Cipher suites for TLS 1.2 and earlier, by their IANA names (`TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384`), separated by `:`, `,` or spaces. |

With a configuration the driver cannot use the connection is not started, its `status` is
`configuration error` and `lastError` tells why. An invalid entry of a list is left out and the rest
of the connection works: the log and `lastError` name it.

## Receiving

A message goes to the first of these whose topic matches: `topicsAsFiles`, `topicsScripted`,
`topicsPubSub`, `topics`. With `topicsScripted` and `topics` every matching entry of the list is used. The driver
subscribes with QoS 1 and a clean session: what is published while it is not connected is lost, except the
retained messages.

Topics below `spBv1.0/` are ignored, and so are the messages this connection publishes itself, which
wildcards may bring back.

### Tag addressing (`realtimeData`)

| Field | Value |
|---|---|
| `protocolSourceConnectionNumber` | The connection's `protocolConnectionNumber`. |
| `protocolSourceObjectAddress` | The topic of the message, with the JSONPath if any. |
| `protocolSourceCommonAddress` | Not used. |
| `protocolSourceASDU` | Type of the value. Only used in commands. |

Where the address comes from:

| Entry | Address |
|---|---|
| `plant1/meters/#` in `topics` | The topic: `plant1/meters/m1/voltage`. |
| `plant1/+/state/$.motor.speed` in `topics` | The topic and the path: `plant1/line2/state/$.motor.speed`. |
| `plant1/line2/state/$.motor.*~` in `topics` | One for each property, without the `$.`: `plant1/line2/state/motor.speed`. |
| a script | The topic and the `id`: `plant1/line2/raw/speed`. |
| an [OPC UA PubSub](#opc-ua-pubsub) message | `<topic>/<PublisherId>/<DataSetWriterId>/<field>`, with `unknown` for an ID that is missing. |

```json
{
  "protocolSourceConnectionNumber": 3701,
  "protocolSourceObjectAddress": "plant1/line2/state/$.motor.speed"
}
```

### Values

The type of a value is found in the payload:

| Payload or property | Tag type | Value |
|---|---|---|
| a number | `analog` | The number. |
| `true` or `false` | `digital` | 1 or 0. |
| other text | `string` | The text. |
| an object, an array or null | `json` | JSON. |

- JSON may be relaxed: single quotes, names without quotes, trailing commas and comments are accepted.
- `sourceDataUpdate.valueJsonAtSource` has the value as JSON.
- A message has no time: `timeTagAtSource` is the time of arrival and `timeTagAtSourceOk` is `false`,
  except for scripts and OPC UA PubSub, which may have one.
- A value is valid when it arrives and stays so: MQTT does not tell that a device is gone. A lost broker
  does not make the tags invalid; `invalidDetectTimeout` of the tag does it when no value comes.
- The driver does not apply `kconv1`/`kconv2` to supervised tags; the data processor does.
- A value longer than 7 MiB is dropped, with an error.
- Up to 100000 values or 256 MiB of them wait for a slow database. Past that only the latest of each tag, and
  then only the newest ones, are kept.
- What waits for a tag whose address or connection was changed is dropped when the driver reads the tags
  again: within a minute, and before it writes again after a database failure.

### JSONPath

A JSONPath starts at the level of the entry that begins with `$`:
`plant1/line2/state/$.motor.speed`.

| Path | Gives |
|---|---|
| `$.motor.speed`, `$['motor']['speed']`, `$.list[0].v`, `$.list[-1:]` | A property, an element. |
| `$.list[*].v`, `$..v`, `$.list[0:2]`, `$.a['x','y']` | Several, as one array in one `json` tag. |
| `$.list[?(@.id=='s1')].v` | Those a filter selects: `==`, `!=`, `<`, `<=`, `>`, `>=`, `&&`, `\|\|`, `!`. |
| `$.*~`, `$.motor.*~` | A tag for each property. |

A path that finds nothing leaves its tag unchanged.

Differences from the JSONPath-Plus of MQTT-SPARKPLUG-B:

- `?(@.ok)` asks for the presence of `ok`, not for its truth: write `?(@.ok==true)`.
- `$..x` always gives an array, also with one match.
- A path with `*~` gives each property once, and also those with a dot in the name.
- These are refused: `^` (parent), `~` in any other place, `[(...)]`, type selectors such as `@number()`,
  and JavaScript in filters, such as `@.id.match(...)`. Use a script.

### Scripts

A script takes values from a payload that is neither a plain value nor JSON, or that needs a calculation.
It is JavaScript, and gives its values in `shared.dataArray`:

```js
const v = JSON.parse(shared.payload)
shared.dataArray.push({ id: 'temperature', value: v.t / 10, timestamp: v.ts })
shared.dataArray.push({ id: 'running', value: v.st === 1, type: 'digital', qualityOk: v.q === 0 })
```

| In | |
|---|---|
| `shared.payload` | Payload as text. |
| `shared.payloadBytes` | Payload as `Uint8Array`, for `new DataView(shared.payloadBytes.buffer)`. |
| `shared.dataArray` | Empty array. |

| Property of an element | Default | Meaning |
|---|---|---|
| `id` | | Last part of the address, required. |
| `value` | | Value, required. |
| `type` | `analog` | Type of the tag created: `analog`, `digital`, `string` or `json`. |
| `qualityOk` | `true` | `false` makes the value invalid. |
| `timestamp` | time of arrival | Milliseconds since 1970, or an ISO 8601 text. |
| `valueString`, `valueJson` | from `value` | Texts to store with the value. |
| `causeOfTransmissionAtSource` | `3` | Cause of transmission. |

- The scripts of a connection share one context. What they leave in `shared`, in `var` variables and in
  functions is kept for the next message, until the connection starts again.
- A script that takes more than 1 second is stopped.
- The language is that of [goja](https://github.com/dop251/goja). There are no modules, files, network
  or timers. Scripts are trusted configuration all the same: whoever edits one can write any value.
- When a script fails nothing of that message is taken. The log has the error once in 10 minutes for each
  script, and `errors` counts all.

### OPC UA PubSub

The messages of `topicsPubSub` are those of OPC UA PubSub (OPC 10000-14) over a broker. The encoding of each
one, JSON or UADP, is found in the message. Each field of each data set gives a value, with the address
`<topic>/<PublisherId>/<DataSetWriterId>/<field>`:

```json
{
  "protocolSourceConnectionNumber": 3701,
  "protocolSourceObjectAddress": "opcua/uadp/data/plant1/boilers/b1/plant1/62541/Temperature"
}
```

- **Metadata.** UADP messages have neither the names of the fields nor, in RawData, their types: they are in the
  metadata, which publishers keep retained in the broker, usually in `<prefix>/uadp/metadata/...`. The entries of
  `topicsPubSub` must cover those topics too: `opcua/uadp/#` does. A data set received before its metadata, or with
  another major version, is left out and counted in `withoutMetaData`. Metadata counts for the broker session it came
  in, so publishers must keep it retained; an empty message in its topic clears it.
- **Publishers without metadata.** With `pubSubFieldPositions` the last level of the address is the position of the
  field: `.../62541/1`. RawData still needs the metadata.
- **JSON** needs no metadata, but uses it when there is one, for the type of 64-bit integers and of null. Messages
  without the network or the data set header are accepted, with `unknown` for the missing IDs. The forms of versions
  1.04 and 1.05 of the standard are read.
- **Time:** the source or server timestamp of the field, or that of the data set or of the message.
- **Quality:** a value whose status, or that of its data set, is Uncertain or Bad is invalid, and so is a field
  without a value. A publisher that is lost does not make its values invalid: its status messages are ignored.
- **Types:** Boolean is `digital`; numbers and StatusCode are `analog`; DateTime, Guid, NodeId, ByteString (in
  Base64) and the texts are `string`; arrays and structures are `json`. A 64-bit integer has all its digits in
  `valueStringAtSource`.
- Chunked UADP messages are put together. RawData has scalars and arrays of one dimension of the basic types, in
  key frames.
- **Signed or encrypted UADP messages are refused** and counted in `errors`. UDP and Ethernet are not supported,
  only a broker.

An entry of `topics` without a JSONPath also takes the JSON messages with `MessageType` `ua-data`, as the
MQTT-SPARKPLUG-B driver does. Use `topicsPubSub` for the rest.

### Creation of tags

With `autoCreateTags` every value received that has no tag gets one, named `MQTT:<connection>:<address>`.
`group1` is `MQTT:<connection>`, `group2` the first level of the topic and `group3` the third. Tags that
exist are never changed. New and changed tags are found within a minute.

A tag is created for each topic: with `#` in a broker that others use, anyone who may publish there creates
tags here. Addresses above 900 bytes get none.

### Files

A message of `topicsAsFiles` is stored in the GridFS bucket `fs` of the database, with the topic as file
name, and replaces the one before it. No tag is written. When messages come faster than the database
takes them only the latest of each topic is stored, and at most 10000 files or 128 MiB wait: past that the
oldest are dropped and counted in `filesDropped`.

## Publishing tags

With `publishTopicRoot` the driver publishes the tags of types `digital`, `analog` and `string` with a
positive `_id`, except command tags and those of the connection itself. Each tag has two topics:

| Topic | Payload |
|---|---|
| `<root>/<group1>/<group2>/<group3>/<ungroupedDescription>` | The value: `12.5`, `true`, `text`. An empty group has no level, and `tag` is used without a description. |
| `<root>/@json-scada/tags/<group1>/<tag>/value`, or `<root>/<tag>/value` without a `group1` | JSON, as below. |

```json
{"value": 12.5, "valueString": "12.5 kV", "valueJson": "12.5", "type": "double", "timestamp": 1750000000123, "good": true}
```

- `type` is `boolean`, `double` or `string`. `timestamp` is `timeTagAtSource`, and is missing for a tag
  without one. `good` is `false` for an invalid tag.
- In a level `/` is written `|`, `+` is written `^`, and `#` is written `@`.
- Messages are retained, with QoS 0. When a tag is deleted or renamed its last message stays in the
  broker.
- **All the tags are published at every connection**, and then each change, in order. While there is no
  broker nothing is stored: the next session starts with the current values.
- Event tags (`isEvent`) are always `false`.
- Up to 100000 changes wait for a slow broker, then only the latest of each tag.
- Two tags with the same groups and description share the first topic. The one by tag is unique.

## Publishing as OPC UA PubSub

With `pubSubTopicPrefix` the driver is an OPC UA PubSub publisher of the same tags. It works with or without
`publishTopicRoot`.

| Key | Default | Meaning |
|---|---|---|
| `pubSubTopicPrefix` | `""` | First levels of the topics, such as `opcua`. Empty publishes nothing. |
| `pubSubPublisherId` | | PublisherId, required, without `/`, `+` and `#`. No other publisher of the broker may have it: the driver clears the metadata it does not know in the topics of this ID. |
| `pubSubEncoding` | `json` | `json` or `uadp`. |
| `pubSubPublishingInterval` | `1` | Seconds between messages, 0.1 to 3600. |
| `pubSubKeyFrameInterval` | `60` | Seconds between messages with all the fields, 1 to 86400. |
| `pubSubGroup1` | `[]` | Values of `group1` to publish. All when empty. |

Each `group1` is a writer group and each `group2` in it a data set, whose fields are the tags. A missing group is
`-`. In a name `/` is written `|`, `+` is written `^` and `#` is written `@`. So that two names never give the same
topic, `|`, `^`, `@`, `%`, control characters and a leading `$` of a name are written as `%` and their code (`|` is
`%7C`), and a group named `-` is `%2D`.

| Topic | Message | Retained |
|---|---|---|
| `<prefix>/<encoding>/data/<publisher>/<group1>/<group2>` | Values. QoS 0. | no |
| `<prefix>/<encoding>/metadata/<publisher>/<group1>/<group2>` | Names, descriptions and types of the fields. QoS 1. | yes |
| `<prefix>/<encoding>/status/<publisher>` | State: Operational, Disabled after a normal stop, or Error, sent by the broker when it loses the driver. QoS 1. | yes |

- The name of a field is the `tag` and its description that of the tag. `digital` is Boolean, `analog` is Double and
  `string` is String.
- A field has its value and `timeTagAtSource`. That of an invalid tag has the status `UncertainLastUsableValue`.
- At each connection the metadata and all the fields are published. Then each interval has a message with the fields
  that changed, with the last value of each: **values in between are not published**. A message has all the fields when
  most of them changed, and once every `pubSubKeyFrameInterval`.
- A tag added, removed or renamed, or with another type or description, gives the metadata a new version, followed by
  a message with all the fields. The version is the time of the change, in seconds since 2000.
- The `DataSetWriterId` comes from the names of the groups, so that it is the same in both nodes and after a restart.
  Two names seldom give the same one; then one of them takes the next free ID, which may change when groups are added.
- The metadata of a data set that is gone is cleared, also when that happened while the driver was stopped. After
  a change of the prefix, encoding or PublisherId the old retained messages stay in the broker: clear them by hand.
- Messages are neither signed nor split into chunks: the broker must accept the size of a whole data set.

## Commands

A `commandsQueue` document for the connection is published in the topic of its
`protocolSourceObjectAddress`.

| Field of the command tag | Meaning |
|---|---|
| `protocolSourceObjectAddress` | Topic, without wildcards. |
| `protocolSourceASDU` | Type of the payload, required: `boolean` (`true` or `false`), `float`, `double`, `int`, `int8`, `int16`, `int32`, `int64`, `uint8`, `uint16`, `uint32`, `uint64`, `datetime` (milliseconds), `string` or `text`. |
| `protocolSourceCommandDuration` | QoS: 0, 1 or 2. |
| `protocolSourceCommandUseSBO` | `true` for a retained message. The broker then gives it again to a device each time it subscribes. |

- An integer type drops the fraction and limits the value to its range. `string` and `text` send
  `valueString`, or the value when it is empty. The value is sent as it is in the queue, without
  `kconv1`/`kconv2`.
- Commands run one at a time in arrival order, and each one at most once. The driver marks it `delivered`
  in one atomic update before anything else, and leaves alone a command already delivered, acknowledged or
  cancelled.
- A command is refused, with a negative acknowledgement, when it is older than 10 seconds, has no type
  or topic, or comes while the broker is not connected. It is not sent later: a command only goes out in the
  session in which it arrived, and not when its `timeTag` is before that session. Keep the clocks of the
  servers synchronized, or commands given right after a connection may be refused.
- The acknowledgement is positive when the message was sent, and with QoS 1 or 2 when the broker has it.
  MQTT does not tell whether a device received it: only a value published afterwards does.

## Sessions

The driver connects to the first of `endpointURLs`. After a failure to connect it tries the next one
at once, and all of them again after 1 second, doubling to 30. A session that was working and is lost
is first tried again at the same broker. A broker that refuses one of the topics counts as a failure.

It connects once the tags of the connection are loaded, and those to publish; while that fails it tries
again every 5 seconds.

## Statistics

| Field | Meaning |
|---|---|
| `status` | `connecting`, `connected`, `disconnected`, `stopped` or `configuration error`. `stats.isConnected` is `true` while the broker is connected. |
| `address` | Broker in use, or being tried. |
| `tags`, `publishedTags` | Tags of the connection, and tags it publishes. |
| `sessions` | Connections made. |
| `messages`, `values`, `files` | Messages received, values taken from them, and files stored. |
| `filesDropped` | Files not stored because too many waited for the database. |
| `withoutMetaData` | OPC UA PubSub data sets left out because their metadata was missing. |
| `published` | Values published, in topics and in OPC UA PubSub messages. |
| `commands` | Commands sent. |
| `errors`, `lastError` | Failures, and the text of the last one. |
| `scanRevision`, `scanOff`, `suppressedPoints`, `busiestPoints` | See [Suppressed points](#suppressed-points). |

## Suppressed points

The driver limits the traffic of the points listed in the `pointSuppressions` collection, written by the
alarm analytics service for chattering points or by an operator who shelves a point. A change passes at
once if none was sent in the last interval of the point. Otherwise the newest value is held and written
when the interval ends.

With the scan of a point off the driver writes no value of it, and marks it as invalid, not topical and
blocked. When the scan is on again its last value received is written. See the
[alarm analytics service](../alarm-analytics/README.md).

## Security events

Whoever may publish in a topic writes the values of its tags, and whoever may publish in the topic of a
command can command the device: MQTT relies on the access control of the broker. Use TLS, a login for each
client, and rules for each topic. This is also so for OPC UA PubSub, whose message security is not supported:
a wrong metadata message gives values to the wrong tags. The driver reports what it sees to the `secEvents` collection (see
the [database schema](../../docs/schema.md)) with `protocol: "mqtt"`:

| Kind | When |
|---|---|
| `tls.cert_rejected` | The certificate of the broker, or that of the driver, was refused. |
| `auth.failed` | The broker refused the login of the driver. |
| `cmd.rejected` | A command refused for its type, value or time. |
| `cmd.object_unknown` | A command without a topic to publish to. |
| `cmd.stale_time` | A command older than its expiry, not sent. |
| `cmd.unnecessary` | A command to the value the supervised tag already had (it is still sent). |
| `flood.controls` | More than 10 commands of the connection within 10 seconds. |

Refused commands are reported one by one; the conditions of the broker once every 10 minutes, with the number
of occurrences in `count`.

## Moving from MQTT-SPARKPLUG-B

The keys of the connection, the addresses, the names of the tags created and the published topics are those
of the [MQTT-SPARKPLUG-B driver](../mqtt-sparkplug/README.md). To move a connection without Sparkplug B, change
its `protocolDriver` to `MQTT` and enable the service. In the Admin UI this turns commands off and the validation of
certificates on: check both afterwards.

A connection that uses both becomes two, with different `clientId`: one `SPARKPLUG-B` with the entries of
`topics` below `spBv1.0/`, and one `MQTT` with the rest. Move the tags whose address is not below `spBv1.0/` to
the second one by changing their `protocolSourceConnectionNumber`. This driver ignores the entries below
`spBv1.0/` and the keys `groupId`, `edgeNodeId`, `deviceId` and `scadaHostId`, and says so in the log.

What changed:

- All the tags are published at each connection. The other driver published only changes, so a broker
  without the retained messages stayed without the values that did not change.
- A command without a type, or that comes while there is no broker, is refused with an acknowledgement.
  The other driver gave none. Old commands expire.
- An invalid entry of `topics` does not stop the others.
- Scripts may use `const` and `let` outside of functions. A `true` in `value` is stored as 1, not 0.
- `cipherList` has IANA names, not those of OpenSSL, and an encrypted PEM key is not supported.
- The JSONPath has some [differences](#jsonpath).

## Testing

`go test ./...` runs the driver against an MQTT broker inside the test: values, JSONPath, scripts, OPC UA
PubSub in both directions and encodings, files, published tags, commands, loss of the broker and TLS.
`go test ./internal/uadp -fuzz FuzzDecode` looks for binary messages that break the decoder. `TestCompat` compares values and
addresses with those of the functions of MQTT-SPARKPLUG-B for the same payloads, in
`internal/clientapp/testdata`.
