# MQTT Unified Namespace publisher

Publishes the assets of the deployed equipment models to an MQTT broker as a Unified Namespace (UNS): ISA-95 topics, plain JSON and report by exception. Protocol driver name: `MQTT-UNS`. Service name: `unspublisher`.

It polls the model views in PostgreSQL. It opens no MongoDB change stream and does not read `realtimeData`; MongoDB is used only for its connection settings, redundancy and statistics. It publishes only: it never subscribes to command topics and cannot change the process.

## Set up

1. Upgraded systems only: load the new driver name into the MongoDB validators, or saving the connection fails with "Document failed validation". The installers do this. By hand: `mongosh json_scada < mongo_seed/b_create-db.js`.
2. In the AdminUI, open **Engineering > Equipment Models > Unified Namespace**. Enter the broker URLs, the enterprise (first topic level) and the credentials, then save. This creates the protocol connection and the driver instance.
3. In each model, turn on **Publish to the Unified Namespace**. In the Assets tab, use **Set UNS paths** or edit each asset. Assets without a path are not published.
4. Optionally set the message (category) and deadband of each attribute. Deploy the model.
5. Start the publisher from the same Unified Namespace dialog.

Model changes are picked up within 30 seconds, without a restart. A change of the connection needs a restart, which the AdminUI requests for services it manages.

## Topics

```
<enterprise>/<unsPath>/<asset>/telemetry
<enterprise>/<unsPath>/<asset>/state
<enterprise>/<unsPath>/<asset>/kpis
<enterprise>/<unsPath>/<asset>/alarms
<enterprise>/<unsPath>/<asset>/meta
<enterprise>/_publishers/<publisher id>/status
<enterprise>/_publishers/<publisher id>/info
```

| Topic | Content | QoS | Retained |
|---|---|---|---|
| `telemetry` | Continuous values | 0 | Yes (option) |
| `state` | Discrete states | 1 | Yes |
| `kpis` | Attributes given the `kpis` category | 0 | Yes (option) |
| `alarms` | One message per change of the alarm flag | 1 | No |
| `meta` | Model, version, properties, units and descriptions | 1 | Yes |
| `status` | `online` or `offline` (also the last will) | 1 | Yes |
| `info` | Assets published and skipped, PostgreSQL state, counters | 0 | Yes |

`unsPath` holds the levels between the enterprise and the asset, such as `site1/area2/line3` (at most 8). The last level is `unsName`, or by default the asset ID in lowercase with other characters replaced by `_`. Levels use lowercase letters, digits, `_` and `-`. The names of the messages above, `events`, `command` and `setpoint` are reserved.

If two assets have the same topic, neither is published and the log and `info` name them.

## Messages

```json
{
  "timestamp": "2026-12-23T12:00:05.120Z",
  "flow": {
    "value": 12.4,
    "unit": "m3/h",
    "quality": "Good",
    "timestamp": "2026-12-23T12:00:05.120Z"
  },
  "pressure": {
    "value": null,
    "unit": "bar",
    "quality": "Bad",
    "timestamp": "2026-12-23T11:58:40.000Z",
    "timestampSource": "server"
  }
}
```

Each message has all the attributes of its category, so a retained message is always complete. The first `timestamp` is the newest one of the attributes. `timestampSource` is `server` when the device gave no valid time.

| Quality | Meaning | Value |
|---|---|---|
| `Good` | Valid and within its age limit | Current |
| `Uncertain` | Valid but older than its age limit | Last known (null for derived attributes) |
| `Bad` | Invalid, unknown tag or no result | Null |

A message is sent when an attribute's quality changes or its value moves by at least its `deadband` from the last one sent. Slow drifts are therefore reported. Without a deadband every change is sent.

## Connection settings

Fields of the `protocolConnections` document that this driver uses:

| Field | Meaning |
|---|---|
| `endpointURLs` | Broker URLs: `mqtt`, `mqtts`, `ws` or `wss`. With several, they are tried in turn, without URL paths |
| `publishTopicRoot` | Enterprise: one or more topic levels |
| `topics` | Models to publish, as `schema.name` or `name`. Empty for all enabled models |
| `clientId` | MQTT client ID. Default `json-scada-uns-<instance>`. In lowercase, it is also the publisher ID |
| `username`, `password` | Broker credentials |
| `useSecurity` | Always use TLS: `mqtt` becomes `mqtts` and `ws` becomes `wss` |
| `chainValidation` | Verify the broker certificate. Can be turned off only with `useSecurity` |
| `rootCertFilePath`, `localCertFilePath`, `privateKeyFilePath`, `pfxFilePath`, `passphrase` | CA and client certificate |
| `options` | JSON text with the options below |

| Option | Default | Meaning |
|---|---|---|
| `pollIntervalMs` | 1000 | Time between polls |
| `modelCheckSeconds` | 30 | Time between checks for changed models |
| `telemetryRetain` | true | Retain `telemetry` and `kpis` |
| `heartbeatSeconds` | 0 | Repeat unchanged values after this time (0 = never) |
| `spoolMaxMB` | 512 | Offline storage limit |
| `spoolMaxHours` | 72 | Oldest message kept offline |
| `replayMessagesPerSecond` | 500 | Rate at which stored messages are sent |

Example: `{"pollIntervalMs": 2000, "telemetryRetain": false}`

## Command line and environment

```
node index.js [instance] [logLevel] [configFile]
```

| Variable | Meaning |
|---|---|
| `JS_MQTTUNS_INSTANCE`, `JS_MQTTUNS_LOGLEVEL` | Used when the arguments are absent |
| `JS_MQTTUNS_SPOOL_DIR` | Offline storage folder. Default `log/uns-spool` |
| `JS_MQTTUNS_PG_CONNECTION_STRING` | PostgreSQL connection string |
| `PGHOST`, `PGPORT`, `PGDATABASE`, `PGUSER`, `PGPASSWORD`, `PGPASSFILE` | Override parts of `postgresqlConnectionString` of the config file ([details](../../docs/postgresql_connection.md)); ignored with a connection string above |

The service user must be able to write to the storage folder. In Docker, mount a volume on `/app/json-scada/log/uns-spool` to keep stored messages when the container is replaced.

## Broker outages

While the broker is unreachable, changes are stored on disk with their original times. After reconnecting, the publisher sends `online`, then the stored messages in order, then the current values, and only then new changes.

- Stored messages carry `"historical": true`, are not retained and use QoS 1.
- Delivery is at least once. The messages sent just before a connection was lost are sent again, so consumers should discard repeated asset, attribute and timestamp combinations.
- New values wait until the replay ends. Set `replayMessagesPerSecond` well above the normal message rate.
- When a storage limit is reached, the oldest messages are dropped and counted in `info`.
- With redundancy, each node has its own storage. A node replays its stored messages only when it is active.

If PostgreSQL is unreachable, `info` shows `"source": "unavailable"` and values become `Uncertain` as they reach their age limits.

## Security

- Use TLS for a broker on another host. The log warns about unencrypted connections and unverified certificates.
- Give each publisher its own user or client certificate.
- Restrict access at the broker. Only the publisher may write to its topics; other clients only read them. The publisher needs no access to command topics.

Mosquitto example for the enterprise `acme` and default client ID:

```
user uns1
topic write acme/+/+/+/telemetry
topic write acme/+/+/+/state
topic write acme/+/+/+/kpis
topic write acme/+/+/+/alarms
topic readwrite acme/+/+/+/meta
topic readwrite acme/_publishers/json-scada-uns-1/#

user mes
topic read acme/#
```

The example fits two path levels plus the asset name; repeat the lines for other depths. Read access to `meta` lets the publisher find and remove its old topics, and read access to its own `status` lets it correct a late `offline`.

## Old topics

When an asset is renamed, moved or removed, the publisher clears its retained topics, including changes made while it was stopped. It recognizes its own topics by the publisher ID in `meta`. It clears nothing while a model cannot be read.

A change of the enterprise or client ID leaves the old retained topics in the broker. Clear them there.

## Redundancy

Several nodes can run the same instance; only the active one connects to the broker. They share the client ID, so the broker ends the session of the former node on a takeover. A takeover takes about 30 seconds.

## Limits

- **Invalid points.** The data processors check every 43 seconds for points that timed out or whose driver stopped. Until then such a point stays `Good`.
- **End of alarms.** An acknowledgement does not reach PostgreSQL by itself. The `"active": false` message is sent with the point's next change.
- **Numbers only.** Text values are not published.
- **Fast changes.** Several changes of a tag within one step on the way to the broker give one message, with the last value. The longest step is usually the write to PostgreSQL: every 2 seconds with the Go data processor and every 0.33 seconds with the Node.js one. For the Go processor, lower `JS_CSDATAPROC_HIST_WRITE_LINGER_MS` for finer detail; its [README](../cs_data_processor-go/README.md) explains the cost. Use the event history for sequence of events.

## Performance

In tests, values reached the broker 0.7 to 2 seconds after their change in MongoDB, mostly the time to reach PostgreSQL. With the default 2-second writes of the Go data processor, expect up to about 4 seconds. Measured with 5,000 assets and 40,000 tags at a 1 s poll, from PostgreSQL to the broker:

| Assets changed per second | Highest latency |
|---|---|
| 1% | 0.7 s |
| 10% | 0.9 s |
| 100% | 3.9 s |

At rest, polling that size used about 5% of one CPU core in PostgreSQL.

## Tests

`npm test` needs no services.
