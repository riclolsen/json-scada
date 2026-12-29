# TELEGRAF driver

Go protocol driver (`protocolDriver: "TELEGRAF"`) that will receive the metrics of [Telegraf](https://github.com/influxdata/telegraf) over HTTP, from an agent it runs itself (`managed`) or from agents installed elsewhere (`external`).

**Under development: it collects nothing yet.** The binary reads and checks the configuration of an instance, then exits. Do not use it in place of the [Telegraf listener](../telegraf-listener/README.md).

## Run

    cd src/telegraf-go
    go build ./cmd/telegrafmanager
    ./telegrafmanager [instance number] [log level] [config file]

The exit code is 0 when the instance and every enabled connection are valid, and 1 otherwise.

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

An external connection also uses `ipAddressLocalBind` (IP address and port), `ipAddresses` (allowed senders, empty for any), `username` and `password` (the route stays closed while one is empty), `localCertFilePath` and `privateKeyFilePath` (required off loopback), `allowTLSv12` and `allowTLSv13`. All enabled external connections of an instance must agree on the bind address and TLS settings.

| Limit | Default | Meaning |
|---|---|---|
| `maxPoints` | 500 | Points of the connection |
| `maxNewPointsPerMinute` | 100 | Automatic creation rate |
| `staleAfterMs` | 60000 | Point timeout; at least three intervals for a managed input |
| `maxSampleAgeMs` | `staleAfterMs` | Older samples are discarded |

The point limits are checked but not yet enforced.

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
    go test ./internal/mapping -run '^$' -fuzz FuzzDecodeAndMap -fuzztime 30s

The golden files of `internal/mapping/testdata` pin the address, tag name, type and value of each point. After an intended change, rewrite them with `go test ./internal/mapping -run TestGolden -update` and review the difference.
