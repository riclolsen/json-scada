# TELEGRAF driver

Go protocol driver (`protocolDriver: "TELEGRAF"`) that will receive the metrics of [Telegraf](https://github.com/influxdata/telegraf) over HTTP, from an agent it runs itself (`managed`) or from agents installed elsewhere (`external`).

**Under development: a pilot.** It collects and stores, but is not packaged, is not in the AdminUI and is not qualified for release. Do not use it in place of the [Telegraf listener](../telegraf-listener/README.md).

## Run

    cd src/telegraf-go
    go build -o telegraf-manager ./cmd/telegrafmanager
    JS_TELEGRAF_BIN=/usr/bin/telegraf ./telegraf-manager [instance number] [log level] [config file]

Host settings, never read from the database:

| Variable | Meaning |
|---|---|
| `JS_TELEGRAF_BIN` | Absolute path of Telegraf 1.40.0 or later. Default: `telegraf` next to the manager. |
| `JS_TELEGRAF_STATE_DIR` | Directory of the generated configurations. Default: a new temporary directory. |

Without a usable Telegraf the external connections still work. Tested on Linux; the Windows code compiles but has not run.

The MongoDB server needs `TELEGRAF` in the driver names of its validators ([b_create-db.js](../../mongo_seed/b_create-db.js) has it for new databases). Both data processors must be from the same version, so that they invalidate the points of a stopped driver.

## Redundancy

One node collects: the active one, while it holds an ownership generation (`ownershipGeneration` of the instance). Others answer 503. Each node needs its own `nodeName`, the same Telegraf and the files and addresses its connections name.

- A node that stops confirming its generation with the database for 12 s stops collecting and kills `telegraf`. Another takes over after 25 to 30 s.
- A takeover loads the stored configuration, including changes not yet applied.
- Two processes with one node name are detected: one gives up for a minute. Fix the names.
- A genuine reading in flight from a former owner can still arrive before the new owner's first one.

## Changing the configuration

The active node follows the database, so a restart is not needed. Changes are looked for every 5 s.

| Change | Takes effect |
|---|---|
| Connection disabled, deleted or moved to another instance | At once |
| `username` or `password` of an external connection | The route closes at once; the new credential works once applied |
| Anything else | When `configRequestedRevision` of the instance changes |

The server is to raise that revision; until the AdminUI supports the driver, do it by hand:

```js
db.protocolDriverInstances.updateOne(
  { protocolDriver: "TELEGRAF", protocolDriverInstanceNumber: 1 },
  { $inc: { configRequestedRevision: 1 } }
)
```

A connection with an error is left out and reported in `stats.configError`; the others run. `telegraf` restarts only when its own input changes, and if the new one ends within 10 s of starting, the previous one is run again. `stats.configAppliedRevision` is the revision in force. A certificate replaced under the same file name needs a restart.

## Behavior

- The managed connections share one `telegraf` process, which posts to a loopback port with a token of that launch. A connection whose configuration Telegraf refuses is left out. After 5 failures in 5 minutes the process is not restarted until a new revision is applied or the driver restarts.
- A batch is answered 204 only after its writes are confirmed. 429 and 503 are retried by the sender; 400, 413, 415 and 422 are not.
- A value is written only when it is newer than the stored one, or comes from a newer owner.
- Each connection reports `isConnected`, `lastError` and counters in `stats`.
- A new point starts invalid. One with `alarmState` 0 also starts true, so that only a bad first sample raises an alarm.
- A state change raises an alarm but no SOE record, since samples carry no device time.
- A point is not created over a tag name or a command of the same address: it is logged and counted.
- Scan suppression (`pointSuppressions`) applies to these points.

## Instance

A `protocolDriverInstances` document with `protocolDriver: "TELEGRAF"`. It must be enabled, allow this node, and have `keepProtocolRunningWhileInactive: false`. The driver does not create it.

## Connections

`commandsEnabled` must be `false`. The `options` string holds a JSON document described by [schema/options.schema.json](schema/options.schema.json). Unknown settings are errors.

Managed, with the default fields of the input:

```json
{
  "version": 1,
  "mode": "managed",
  "input": {"plugin": "mem", "intervalMs": 10000},
  "mapping": {"namespace": "SERVER_A", "groups": ["Infrastructure", "SERVER_A", "Memory"]}
}
```

External:

```json
{
  "version": 1,
  "mode": "external",
  "mapping": {
    "namespace": "PLANT_IT",
    "rules": [
      {
        "measurement": "net_response",
        "identityTags": ["host", "server", "port", "protocol"],
        "fields": {"result_code": {"type": "digital", "trueValues": [0]}}
      }
    ]
  }
}
```

A stock agent sends to an external connection with:

```toml
[[outputs.http]]
  url = "https://scada.example.com:51940/telegraf/v1/connections/4103/write"
  username = "plant-it"
  password = "${JSONSCADA_PASSWORD}"
  tls_ca = "/etc/telegraf/jsonscada-ca.pem"
  metric_batch_size = 100
  data_format = "json"
  json_timestamp_units = "1ms"
  use_batch_format = true
  non_retryable_statuscodes = [400, 413, 415, 422]
```

`GET /telegraf/v1/health` on that listener answers 200 on the node that collects and 503 otherwise.

An external connection also uses `ipAddressLocalBind` (IP address and port), `ipAddresses` (allowed senders, empty for any), `username` and `password` (the route stays closed while one is empty), `localCertFilePath` and `privateKeyFilePath` (required off loopback), `allowTLSv12` and `allowTLSv13`. All enabled external connections of an instance must agree on the bind address and TLS settings.

| Limit | Default | Meaning |
|---|---|---|
| `maxPoints` | 500 | Points of the connection |
| `maxNewPointsPerMinute` | 100 | Automatic creation rate |
| `staleAfterMs` | 60000 | Point timeout; at least three intervals for a managed input |
| `maxSampleAgeMs` | `staleAfterMs` | Older samples are discarded |

## Managed inputs

[internal/catalog/catalog.json](internal/catalog/catalog.json) lists the supported inputs with their settings, fields and required identity tags: `cpu`, `disk`, `mem` and `net_response`. `snmp` and `mongodb` are not yet supported.

## Mapping

- The point address is `measurement/tag=value/.../field`, with the identity tags sorted. `%`, `~`, `/`, `=` and control characters are percent-encoded.
- The tag of a new point is the namespace and the address parts joined with `~`, such as `SERVER_A~cpu~cpu=cpu0~usage_idle`.
- Without a declared `type`, numbers are analog, booleans digital and texts string. Text is never read as a number.
- `trueValues` makes a digital of numbers or texts: listed values give 1, others 0. A value of the other kind is rejected.
- Integers beyond ±(2^53 − 1) are rejected unless the field is a `string`. Telegraf writes a large float without a decimal point, so it is rejected too.
- Only `quality: "assumeGood"` is supported.
- `timeTagAtSource` stays null, so that samples are not taken as events of a device.

## Test

    go test -race ./...
    JS_TG_TEST_MONGO='mongodb://127.0.0.1:27017/?directConnection=true' go test ./internal/store
    JS_TELEGRAF_BIN=/usr/bin/telegraf go test ./internal/render
    go test ./internal/mapping -run '^$' -fuzz FuzzDecodeAndMap -fuzztime 30s

The golden files of `internal/mapping/testdata` pin the address, tag name, type and value of each point. After an intended change, rewrite them with `go test ./internal/mapping -run TestGolden -update` and review the difference. The `internal/manager` ownership tests use the same server as the store tests.

The store tests need a MongoDB server and use databases of their own. Without the variables, those tests are skipped.
