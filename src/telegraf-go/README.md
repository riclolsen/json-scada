# TELEGRAF driver

Go protocol driver (`protocolDriver: "TELEGRAF"`) that receives the metrics of [Telegraf](https://github.com/influxdata/telegraf) over HTTP, from an agent it runs itself (`managed`) or from agents installed elsewhere (`external`), and publishes JSON-SCADA tags through any Telegraf output plugin (`output`).

Tested platforms and restrictions: [support](#support-and-restrictions). Load and recovery figures: [measured limits](#measured-limits).

## Installation

The installers, the Windows setup and the Docker images ship the driver as `bin/telegraf-manager` with an automatically started service (`telegraf_manager`, on Windows `JSON_SCADA_telegraf_manager`) and install Telegraf 1.40.0 or later. They do not start a Telegraf service of their own. Fresh demo databases enable instance 1 and the managed `TELEGRAFHOST` memory connection (2005) with automatic tag creation. On an existing database without a TELEGRAF instance, create one and add a connection in the AdminUI.

## Run

    cd src/telegraf-go
    go build -o telegraf-manager ./cmd/telegrafmanager
    JS_TELEGRAF_BIN=/usr/bin/telegraf ./telegraf-manager [instance number] [log level] [config file]

Host settings, never read from the database:

| Variable | Meaning |
|---|---|
| `JS_TELEGRAF_BIN` | Absolute path of Telegraf 1.40.0 or later. Default: `telegraf` next to the manager, else `/usr/bin/telegraf` (Windows: `platform-windows\telegraf-runtime\telegraf.exe`). |
| `JS_TELEGRAF_STATE_DIR` | Directory of the generated configurations. Default: a new temporary directory. |
| `JS_TELEGRAF_SECRETS` | Absolute path of the secrets file, for the inputs that need one. Default: `telegraf-secrets.json` next to `json-scada.json`. |
| `JS_TELEGRAF_ALLOW_PLAIN_HTTP` | `true` lets an external listener off loopback serve without a certificate. Only behind a TLS proxy. |

`telegraf-manager check-telegraf [path]` checks that a Telegraf takes the configuration of every ready-made input. The other plugins are checked when their connection is applied. Run it before replacing the installed one; the Windows updater does.

Without a usable Telegraf the external connections still work.

The MongoDB server needs `TELEGRAF` in the driver names of its validators ([b_create-db.js](../../mongo_seed/b_create-db.js) has it for new databases). Both data processors must be from the same version, so that they invalidate the points of a stopped driver.

## Redundancy

One node collects: the active one, while it holds an ownership generation (`ownershipGeneration` of the instance). Others answer 503. Each node needs its own `nodeName`, the same Telegraf and the files and addresses its connections name.

- A node that stops confirming its generation with the database for 12 s stops collecting and kills `telegraf`. Another takes over after 25 to 30 s.
- A takeover loads the stored configuration, including changes not yet applied.
- The nodes' clocks may differ: takeover was tested with 10 minutes either way. Samples keep the time of the node or agent that took them, so keep clocks synchronized for the historian.
- Two processes with one node name are detected: one gives up for a minute. Fix the names.
- A genuine reading in flight from a former owner can still arrive before the new owner's first one.

### Recovery times

Measured with 10 s intervals, a three-member replica set, one managed input and one agent over HTTPS. Seconds from the fault of the active node:

| Fault | New owner | First agent sample | First managed sample |
|---|---|---|---|
| Process killed or stopped, host paused | 24-30 | 25-30 | 28-38 |
| Database link of the node cut | 23-26 | 24-28 | 30-34 |

Stopping the service does not release ownership, so a planned stop takes as long as a crash. A MongoDB primary stepdown caused no gap. Losing the primary made the active node give up after 12 s and take over again; samples were at most 20 s old.

## Changing the configuration

The active node follows the database, so a restart is not needed. Changes are looked for every 5 s.

| Change | Takes effect |
|---|---|
| Connection disabled, deleted or moved to another instance | At once |
| `username` or `password` of an external connection | The route closes at once; the new credential works once applied |
| Anything else | When `configRequestedRevision` of the instance changes |

An edit saved after the request is not applied with it, and holds it back until it is asked for too, as only the latest documents are stored; the log says so. A takeover, start or restart loads everything saved.

The child keeps the mapping it was started with until the new one replaces it, so a sample is never stored under the configuration of another input. A changed `staleAfterMs` is written to the existing points once the connection collects with it; a timeout an operator changed on a point stays. Points carry the driver's value in `telegrafAutoTimeout`.

The server raises that revision. Every save raises `configSavedRevision`, before and after it is written; `configRequestedRevision` follows it after a few seconds when "restart drivers on connection change" is on in the system settings, else when **Apply** is selected in the AdminUI. Starting or restarting the service also applies. The driver is not restarted to apply a change.

A connection with an error is left out and the others run. Invalid options are reported in `stats.configError`; a missing secret or a configuration Telegraf refuses, in `stats.lastError`. `telegraf` restarts only when its own input changes, and if the new one ends within 10 s of starting, the previous one is run again until another change is applied. A connection that became external is not collected by it. `stats.configAppliedRevision` is the revision in force. A certificate replaced under the same file name needs a restart.

## Behavior

- The [ready-made inputs](#ready-made-inputs) share one `telegraf` process. A connection with [any other plugin](#any-telegraf-plugin) has a process of its own, as a plugin that cannot start or connect may end it. Each takes about 45 MiB, plus the program file they share. A process talks to the driver through a loopback port with a token of that launch. A connection whose configuration Telegraf refuses, or whose secret is missing, is left out and tried again every minute; this does not interrupt the others until it can be included. After 5 failures in 5 minutes the process rests until the next of these tries, within a minute.
- A batch is answered 204 only after its writes are confirmed. 429 and 503 are retried by the sender; 400, 413, 415 and 422 are not.
- A value is written only when it is newer than the stored one, or comes from a newer owner.
- Each connection reports `isConnected`, `lastError` and counters in `stats`.
- A new point starts invalid. One with `alarmState` 0 also starts true, so that only a bad first sample raises an alarm.
- A state change raises an alarm but no SOE record, since samples carry no device time.
- No point is created for a connection that was deleted or disabled.
- A point is not created over a tag name or a command of the same address: it is logged and counted.
- Scan suppression (`pointSuppressions`) applies to these points. A held value is acknowledged before it is written: a failed write is tried again, but the value is in memory only and is lost if the driver stops, the ownership moves or a change of the connection is applied first.

## Instance

A `protocolDriverInstances` document with `protocolDriver: "TELEGRAF"`. It must be enabled, allow this node, and have `keepProtocolRunningWhileInactive: false`. The driver does not create it.

## Connections

Create the instance in **Driver Instances** and its connections in **Protocol Connections**. The form lists the plugins and their settings, validates and [previews](#preview) a draft, edits the mapping rules and shows the `outputs.http` block for its agent. `commandsEnabled` must be `false`. The `options` string holds a JSON document described by [schema/options.schema.json](schema/options.schema.json). Unknown settings are errors.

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

### Agents and redundancy

Set up either of:

- **One output per node.** The agent has an `[[outputs.http]]` for each node. The standby answers 503, which the agent logs as an error, and keeps its own buffer. After a takeover, buffered samples older than `maxSampleAgeMs` are discarded.
- **A load balancer or virtual address** that follows the health check. The certificate must name what the agents connect to. The listener sees the address of the balancer, so `ipAddresses` can then only allow the balancer, and must be restricted there instead.

In tests a takeover stopped external collection for about 30 s.

An address that fails to authenticate 10 times in a minute on a connection gets 429 on that connection, with the right password too. Agents that share a connection behind one address are blocked together.

An external connection also uses `ipAddressLocalBind` (IP address and port), `ipAddresses` (allowed senders, empty for any), `username` and `password` (the route stays closed while one is empty), `localCertFilePath` and `privateKeyFilePath` (required off loopback), `allowTLSv12` and `allowTLSv13`. All enabled external connections of an instance must agree on the bind address and TLS settings.

| Limit | Default | Meaning |
|---|---|---|
| `maxPoints` | 500 | Points of the connection |
| `maxNewPointsPerMinute` | 100 | Automatic creation rate |
| `staleAfterMs` | 60000 | Point timeout; at least three intervals for a managed input |
| `maxSampleAgeMs` | `staleAfterMs` | Older samples are discarded |

## Any Telegraf plugin

The AdminUI lists every input and output plugin of the Telegraf the active node runs, and builds the form of a plugin from what that Telegraf prints for it (`telegraf plugins`, `telegraf config --section-filter`). The instance must be running. A setting that the documentation of a plugin does not show, as those of a data format, is added by its Telegraf name.

An input with `config` instead of `settings` takes the Telegraf settings of any plugin:

```json
{
  "version": 1,
  "mode": "managed",
  "input": {
    "plugin": "modbus",
    "intervalMs": 10000,
    "config": {
      "name": "meter",
      "controller": "tcp://192.0.2.30:502",
      "holding_registers": [{"name": "voltage", "address": [0], "data_type": "INT16", "byte_order": "AB", "scale": 0.1}]
    }
  },
  "mapping": {"namespace": "METER_1"}
}
```

Without `rules`, each field becomes a point, identified by all the tags of its metric. A tag whose value changes then gives new points: write rules that name the identity tags, or take them from a preview and remove what does not identify the point. `"*"` stands for any measurement, any field and, alone, all tags.

An output publishes the values of JSON-SCADA tags:

```json
{
  "version": 1,
  "mode": "output",
  "output": {
    "plugin": "mqtt",
    "config": {
      "servers": ["tcp://192.0.2.40:1883"],
      "topic": "plant/{{ .Tag \"tag\" }}",
      "username": "scada",
      "password": {"@secret": "plant-broker"},
      "data_format": "json"
    }
  },
  "source": {"group1": ["KAW2"], "tags": ["PLANT_STATUS"], "intervalMs": 5000, "measurement": "jsonscada"}
}
```

- `source` takes the tags of the groups and the tags named; with neither, all supervised, calculated and manual tags, except system ones. The limit is 20,000 tags per connection. Commands are never published.
- Each value is a metric named `measurement` with the tags `tag`, `group1`, `group2` and `group3` and the fields `value` (digitals are 0 or 1) or `text`, and `invalid`. Its time is the source time when it is good, else the processing time.
- Values that changed are sent at each interval, a fast change in between is not seen, and all are sent again every 10 minutes and after a start. Telegraf keeps up to 100,000 values in memory while the target cannot be reached; they are lost if the process ends.
- `stats.valuesPublished` counts the values handed to Telegraf. An error of the target is in `stats.lastError`.

### Restrictions

[policy.json](internal/catalog/policy.json) has what is refused, by the server and by the driver:

- Plugins that run commands or work with files of the host, such as `exec`, `execd`, `tail` and `file`. They are not listed.
- Settings that name a program or data file of the host, and those the driver sets itself, such as `interval`, `tags` and the metric filters. Certificate and key files are allowed.
- Credentials in the database: a password, token, connection string or header with credentials is `{"@secret": "name"}`, the name of an entry of the [secrets file](#secrets-file). Any text setting may be one; in the lists of the form it is written `@secret:name`.

Whoever may edit connections chooses the address a secret is sent to. Give each entry only the rights its connection needs.

## Ready-made inputs

[internal/catalog/catalog.json](internal/catalog/catalog.json) lists the inputs with a short form, known fields, units and required identity tags: `cpu`, `disk`, `mem`, `mongodb`, `net_response`, `snmp` and `snmp_oids`.

### Secrets file

The inputs that need a credential name an entry of the secrets file of the host (`JS_TELEGRAF_SECRETS`): a JSON object readable by its owner only (`chmod 600`), the same on every node. An entry is a connection string (`mongodb`), an object (SNMP) or, for [any other plugin](#any-telegraf-plugin), an object with a `value`:

```json
{
  "local-mongodb": "mongodb://monitor:password@127.0.0.1:27017/?directConnection=true&authSource=admin",
  "core-switch": {"agent": "udp://192.0.2.10:161", "version": 3, "secName": "monitor", "authProtocol": "SHA", "authPassword": "auth-password", "privProtocol": "AES", "privPassword": "priv-password"},
  "old-ups": {"agent": "udp://192.0.2.20:161", "version": 2, "community": "read-only-community"},
  "plant-broker": {"value": "broker-password"}
}
```

- An entry of the ready-made inputs holds the whole destination, so whoever edits the database can neither read the credential nor send it to another address. It is refused as `{"@secret": "name"}`, which only takes entries with a `value`.
- A connection string with the user of JSON-SCADA itself is refused.
- A change of the file is noticed within a minute and restarts `telegraf`.

### SNMP

Both inputs only read. `secret` names the agent entry; `timeoutMs` (2000) and `retries` (1) are optional.

- `snmp` reads the interface table (IF-MIB). Points are tagged by the agent host (`source`) and `ifName`. By default: `ifOperStatus` (digital, on = up) and the input and output byte counters.
- `snmp_oids` reads up to 64 scalar values, listed in `oids` as `name=numeric.OID`, such as `uptime=1.3.6.1.2.1.1.3.0`. Their type follows the value.

```json
{
  "version": 1,
  "mode": "managed",
  "input": {"plugin": "snmp", "intervalMs": 10000, "settings": {"secret": "core-switch"}},
  "mapping": {"namespace": "CORE_SWITCH"}
}
```

SNMP version 3 is preferred. Passwords and the community may not have quotes, backslashes, `$` or control characters. An agent that does not answer makes the points stale.

### MongoDB

The `mongodb` input reads the server metrics of one MongoDB server. Its only setting, `uriSecret`, names an entry of the secrets file of the host:

```json
{
  "version": 1,
  "mode": "managed",
  "input": {"plugin": "mongodb", "intervalMs": 10000, "settings": {"uriSecret": "local-mongodb"}},
  "mapping": {"namespace": "_SysMongoDB", "groups": ["_SysMongoDB", "127.0.0.1:27017"]},
  "limits": {"maxNewPointsPerMinute": 500}
}
```

The connection string is an entry of the [secrets file](#secrets-file).

- Give the monitoring user the role `clusterMonitor` only. The user of JSON-SCADA itself is refused.
- Percent-encode spaces, quotes, backslashes and `$` in the user name and password.
- The points are tagged by the server address, such as `_SysMongoDB~mongodb~hostname=127.0.0.1:27017~active_reads`. There are about 170, more than the default creation rate takes in one minute.
- An unreachable server or a refused password makes the points stale and does not stop the other inputs. The reason is in the log of the driver.

The shipped Grafana dashboard `JSON SCADA Filtered Group1/2` has the selection above saved. It is loaded at installation only: on an existing system, select `_SysMongoDB`, the server and the tag in its three lists and save it.

## Preview

**Preview** of a connection form shows what the draft, saved or not, would do: each value with its point address, tag name, type and whether the point exists, would be new or conflicts with another tag. No point, value or command is written. The instance must be running.

| Mode | What it reads | Time limit |
|---|---|---|
| Managed | Runs `telegraf --once` with the input of the draft: **the device is contacted**. An input that is sent its data gets 8 s to receive some; one that reports at the next interval, as `statsd`, shows none | 15 s |
| External | The next batch that arrives on the route. A saved, applied and enabled connection is needed; creation of tags may be off | 60 s |
| Output | Telegraf checks the configuration; the first 50 values that would be sent are shown. **Nothing is sent** | 15 s |

The result lists selected fields that returned no data, points of the connection the sample did not have and the error lines of `telegraf`, up to 50 values and 64 KiB. One preview per instance runs at a time. It is kept in `telegrafPreviews` for two minutes, readable by the administrator who asked for it.

## Mapping

- The point address is `measurement/tag=value/.../field`, with the identity tags sorted. `%`, `~`, `/`, `=` and control characters are percent-encoded.
- The tag of a new point is the namespace and the address parts joined with `~`, such as `SERVER_A~cpu~cpu=cpu0~usage_idle`.
- Without a declared `type`, numbers are analog, booleans digital and texts string. Text is never read as a number.
- `trueValues` makes a digital of numbers or texts: listed values give 1, others 0. A value of the other kind is rejected.
- Integers beyond ±(2^53 − 1) are rejected unless the field is a `string`. Telegraf writes a large float without a decimal point, so it is rejected too.
- Only `quality: "assumeGood"` is supported.
- `timeTagAtSource` stays null, so that samples are not taken as events of a device.

## Measured limits

One active node and a three-member MongoDB 8.3 replica set on one Xeon E5-2666 v3 host (40 threads), write concern majority, external connections sending every 10 s in batches of 100. Milliseconds, p95; no batch was retried or lost.

| Points, connections | Updates/s | POST to 204 | Sample to processed value | Manager CPU (one core = 100%), memory |
|---|---|---|---|---|
| 1,000, 1 | 100 | 124 | 159 | 2%, 25 MiB |
| 10,000, 1 | 1,000 | 125 | 195 | 14%, 29 MiB |
| 10,000, 8 | 1,000 | 278 | 554 | 16%, 50 MiB |
| 10,000, 32 | 1,000 | 950 | 1,790 | 16%, 96 MiB |

- Plan for up to 1,000 updates/s on existing points over at most 32 connections. A slower database or network lowers this.
- A connection writes one batch at a time: about 1,200 updates/s with batches of 100.
- At 3,100 to 3,900 updates/s the driver accepted everything but the [data processor](../cs_data_processor/) fell 13 to 40 s behind (Go and Node.js versions alike).
- Creating 10,000 new points took 220 s with one connection and under 70 s with eight.

## Support and restrictions

| Platform | Status |
|---|---|
| Linux x86-64 (Ubuntu 24.04, Rocky 9, the `telegraf` Docker image) | Tested with Telegraf 1.41.0, both data processors |
| Linux arm64 | Builds; not run |
| Windows x64 | Compiles; not run, nor the setup or the updater |
| Ubuntu 26.04, RHEL 10, `Dockerfile.percona` | Not run |

- A state change raises an alarm but no SOE record.
- Commands are not supported.
- A manager killed by force leaves its `jsonscada-telegraf-*` directory, readable by its user only, in the temporary directory.

## Test

    go test -race ./...
    JS_TG_TEST_MONGO='mongodb://127.0.0.1:27017/?directConnection=true' go test ./internal/store
    JS_TELEGRAF_BIN=/usr/bin/telegraf go test ./internal/render
    JS_TG_TEST_MONGO='mongodb://127.0.0.1:27017/?directConnection=true' JS_TELEGRAF_BIN=/usr/bin/telegraf go test ./internal/manager ./internal/tagfeed
    go test ./internal/mapping -run '^$' -fuzz FuzzDecodeAndMap -fuzztime 30s

The golden files of `internal/mapping/testdata` pin the address, tag name, type and value of each point. After an intended change, rewrite them with `go test ./internal/mapping -run TestGolden -update` and review the difference. The `internal/manager` ownership tests use the same server as the store tests.

The store tests need a MongoDB server and use databases of their own. Without the variables, those tests are skipped.

`tools/load` measures the limits above against a running manager. It deletes the TELEGRAF connections of its database, so it only takes one with `load` or `test` in the name; see `go run ./tools/load -h`. The instance must exist.
