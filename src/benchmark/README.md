# Realtime data path benchmark

The benchmark measures throughput and latency through the {json:scada} realtime data path.

```
iec104loadgen --IEC 104--> iec104client
dnp3loadgen   --DNP3-----> dnp3-client
opcualoadgen  --OPC UA---> opcua-client
```

All three clients write to MongoDB, where the data processor updates `realtimeData`, `hist` and `soeData`.

The runner starts a throwaway MongoDB replica set in Docker (one or more images, such as MongoDB and
Percona Server for MongoDB) or uses an existing server given by URL, seeds the {json:scada} schema and
the selected protocol connections with the requested number of tags. For each supported mode it steps
the load generator through the requested rates and records what the data processor achieved.

## Requirements

- Docker, with permission to run containers on the host network (Linux); also with `--mongo-url`,
  where a throwaway `--tools-image` container runs `mongosh` to seed the schema
- Go (builds the selected clients and load generators and, by default, the Go data processor into `work/bin`)
- Node.js 22.24+; run `npm install` here once
- For `--processor node`: `npm install` in `src/cs_data_processor`
- Free local ports: 27117 (mongod), 2406 (IEC 104), 2407 (load generator control), 8091 (processor metrics), 4842 (OPC UA), and consecutive ports starting at 20000 for the DNP3 outstations. All can be changed.

## Usage

```bash
cd src/benchmark
npm install
node run-benchmark.js                 # IEC 104, 10k-200k tags, both modes
npm run quick                         # 10k IEC 104 tags, 2k values/s, short windows
node run-benchmark.js --protocols iec104,dnp3,opcua --sizes 200000 --rates 1000,3000
JS_CSDATAPROC_WRITE_QUEUE_SIZE=262144 node run-benchmark.js --protocols opcua --sizes 200000 --rates 1000 --duration 10 --warmup 3
node run-benchmark.js --sizes 50000 --modes queue --rates 5000,15000 --processor node
node run-benchmark.js --mongo-image mongo,percona          # MongoDB 9.0 and Percona, same tables
node run-benchmark.js --mongo-image mongo,percona9,percona9-inmemory --inmemory-gb 16
node run-benchmark.js --mongo-url 'mongodb://user:pw@db1:27017,db2:27017/?replicaSet=rs1&authSource=admin'
```

| Option | Default | Meaning |
|---|---|---|
| `--protocols` | `iec104` | Comma-separated list of `iec104`, `dnp3` and `opcua`. |
| `--sizes` | `10000,50000,100000,200000` | Tag counts; each protocol and size gets a fresh database |
| `--modes` | `changestream,queue` | `changestream`: the driver updates `realtimeData.sourceDataUpdate` and the processor reads the change stream. `queue` (IEC 104 only): the driver inserts into the TTL `sourceDataQueue` and the processor polls it (`JS_IEC104_SOURCE_DATA_QUEUE=1`, `JS_CSDATAPROC_SOURCE_QUEUE=true`) |
| `--rates` | `1000,3000,6000,10000` | Values per second the load generator sends, in steps |
| `--duration` | `30` | Measured seconds per rate |
| `--warmup` | `10` | Seconds at the new rate before measuring |
| `--digital-pct` | `20` | Share of digital points; the rest are analog |
| `--processor` | `go` | `go` (`src/cs_data_processor-go`) or `node` (`src/cs_data_processor`) |
| `--mongo-image` | `mongo:9.0` | MongoDB images, comma-separated; each gets a full run (every size and mode) and its own rows in the tables. `IMAGE#inMemory` runs Percona's [in-memory engine](https://docs.percona.com/percona-server-for-mongodb/9.0/inmemory.html) (no journal or checkpoints; the replica set gets `writeConcernMajorityJournalDefault: false`). Shortcuts: `mongo` (`mongo:9.0`), `percona` (`percona/percona-server-mongodb:latest`), `percona9` (`percona/percona-server-mongodb:9.0`), `percona9-inmemory` (`percona/percona-server-mongodb:9.0#inMemory`) |
| `--cache-gb` | `2` | WiredTiger cache size of the container |
| `--inmemory-gb` | `8` | In-memory engine size: all data must fit, the historian and the oplog included (use 16 for 200k tags) |
| `--mongo-url` | none | Use this server instead of a container: a replica set or sharded cluster (change streams need one), reachable from this host. `--mongo-image`, `--cache-gb`, `--mongo-port` and `--container` are then ignored |
| `--db-name` | `json_scada`; `json_scada_bench` with `--mongo-url` | Database the components use. With `--mongo-url` it is dropped and recreated for each size, and dropped at the end, only if this benchmark created it (it holds a `benchmarkInfo` collection); a database of that name without it stops the run. Do not point it at a production database name |
| `--tools-image` | `mongo:9.0` | Image whose `mongosh` seeds a `--mongo-url` server |
| `--cpu-container` | none | With `--mongo-url`, a local container whose CPU is sampled as "mongod CPU %"; without it the column shows `-` |
| `--mongo-port`, `--iec-port`, `--control-port`, `--metrics-port` | `27117`, `2406`, `2407`, `8091` | Local ports |
| `--dnp3-port` | `20000` | First DNP3 outstation port. Each additional outstation uses the next port. |
| `--opcua-port` | `4842` | OPC UA server port on loopback. |
| `--settle-timeout` | `900` | Maximum seconds to wait for the processor to go idle |
| `--workdir` | `work` | Binaries, logs, SQL output, results |
| `--container` | `jsbench_mongo` | MongoDB container name (removed and recreated) |
| `--keep` | off | Leave the last MongoDB container running (with `--mongo-url`, the last database in place) for inspection |
| `--skip-build` | off | Reuse the binaries in `work/bin` |

Environment variables `JS_CSDATAPROC_*` and `JS_IEC104_*` are passed to the processor and the driver
(for example `JS_CSDATAPROC_HIST_WRITERS=2`) and are listed in the report. The runner sets
`SOURCE_QUEUE`, `SOURCE_DATA_QUEUE`, `METRICS_PORT` and `SQL_FILES_PATH` itself.

For a 200,000-point DNP3 or OPC UA run with the Go processor, `JS_CSDATAPROC_WRITE_QUEUE_SIZE=262144`
provides room for the startup burst in the processor's output queues. Check the initial acquisition
table's Dropped column when comparing configurations.

## What a run does

For each protocol and size:

1. Starts `mongod` in Docker with the settings of the Docker image (`supervisord.conf`) and initiates the
   replica set, or, with `--mongo-url`, checks the server and recreates the benchmark database. Then
   loads `mongo_seed` (`b_create-db.js` with `mongosh`, `realtime_data.json` with every number a
   double, as `mongoimport` stores it).
2. Inserts the driver instance, connections and tags. IEC 104 uses connection 81 with a daily
   interrogation. DNP3 uses one connection per outstation, an integrity scan on startup and
   unsolicited class 1 events. The runner distributes the tags evenly, with at most 50,000 per
   outstation. A 200,000-tag run uses four outstations. Analog and binary inputs each start at index
   zero and use separate groups in the database. OPC UA uses one loopback endpoint with preconfigured
   Double and Boolean variables and a 100 ms publishing interval. The client distributes the
   variables across subscriptions of up to 10,000 data items each.

For each mode supported by the protocol:

1. Starts the load generator, the processor and, once the processor reports `processActive`, the driver.
2. Waits for the interrogation to finish or for the OPC UA server to register all monitored items.
   Then it waits for the data processor to settle and compares every point's `realtimeData.value`
   with the generator's initial value.
3. For each rate: sets the rate, waits `--warmup` seconds, resets the processor metrics, measures for
   `--duration` seconds while sampling mongod CPU, stops the load, waits until the processor is idle
   (drain time) and compares `realtimeData.value` with the last value sent for every point that changed
   during the step (from the rate change to the end of the drain).

The load generator picks random points; analog values drift by up to ±1 per change and digital points
toggle. Sends wait for room in the IEC 104 window, so when the driver cannot keep up, "Sent/s" falls
below the target. For DNP3, the generator limits outstanding events per outstation, reports
application-confirmed events as sent and waits for pending confirmations before the final value check.
OPC UA counts changes submitted to the simulator, which can combine changes to a variable before publishing.

## Results

`work/json-scada.json` holds the connection string the components use, credentials included: it stays
in the gitignored work folder; the console and the results show it with credentials hidden.

Each run writes `work/results-<time>.md` (two tables) and `.json` (all fields plus settings), and prints
them. The initial acquisition table gives, per protocol, size and mode, how long the processor took
to settle after interrogation or monitored item setup, how many points lack their initial value and how many processor operations
were dropped on backpressure. The spontaneous changes table has one row per rate. Process logs
are in `work/logs/`, and the first mismatches for a rate are in
`work/logs/mismatches-<protocol>-<size>-<mode>-<rate>.log`.

| Column | Source |
|---|---|
| Sent/s | Load generator: IEC 104 values sent, DNP3 events confirmed, or OPC UA changes submitted during the window |
| Processed/s | Processor `changesProcessed` over the window |
| End-to-end p50 / p90 / p99 ms | Processor `endToEnd`: driver receive time to the `realtimeData` write |
| Driver to processor p50 / p99 ms | Processor `sourceToRecv`: driver receive time to the processor reading it |
| realtimeData write p50 / p99 ms | Processor `bulkWrite` |
| mongod CPU % | Mean of `docker stats` samples during the window (100% = one core) |
| Drain s | Time for pending DNP3 confirmations and processor drain after the load stops |
| Dropped | Processor `droppedOnBackpressure` (historian, SOE or SQL queues full) |
| Wrong final values | Points changed during the step whose `realtimeData.value` differs from the last value sent, after the drain |

Latency measurement starts when the driver receives a value and includes MongoDB and data processor time.
When the IEC 104 driver's acquisition buffer (10,000 values) is full, the driver waits
for room and so slows the load generator ("Sent/s" below the target); it discards values only when the
buffer stays full for 10 s. Discarded values show as wrong final values when they were a point's last
change, and as points without their interrogated value.
