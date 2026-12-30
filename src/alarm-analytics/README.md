# Alarm analytics

Finds the points that chatter (change state again and again) and limits their traffic where it starts, in
the protocol driver. That removes their load from MongoDB, the data processor and the historian, and their
alarms from the operators. It also groups the alarms of one event, such as a trip, into an incident with its
probable cause, and finds the sensors that got worse: noise, spikes and wrong clocks.

No real plant data is available, so every result comes from simulated scenarios. They show that the logic
does what it should on a described event. They cannot show how often such events happen in a real plant.

## The service

`alarm-analytics` runs on the server, one active node at a time.

```text
driver ──► gate ──► MongoDB ──► data processor ──► hist (PostgreSQL)
             ▲                                        │ every 10 s
             └── pointSuppressions ◄── alarm-analytics ◄┘
```

For the chatter control it reads the new `hist` rows every 10 seconds, and for the incidents the new
alarms of `alarmsData` every 2 seconds. The sensor health reads PostgreSQL once an hour. The service opens no change stream and does not read `realtimeData`
periodically, so it adds no load to the data processors.

### Chatter control

| Level | When | What happens |
|---|---|---|
| **Throttled** | A digital point changes more than 5 times in a minute, or an analog one more than 60 times, back and forth | The driver sends the newest value every 10 s |
| **Shelved** (digital only) | It still chatters 2 minutes later | One value per minute, and its alarms are disabled |
| **Released** | At most one change in 10 minutes (analog: at most 20 per minute) | Everything returns to normal. If the point is in alarm, the alarm is raised. |

**By default it only observes:** it writes to `suppressionLog` what it would have done and changes
nothing. To let it act, create a policy with `"mode": "enforce"`.

- The last value always arrives, at most one interval late. Changes in between are lost.
- If the service stops, the drivers end every suppression by themselves within 30 minutes. Disabled alarms
  stay disabled until the service is back or a person releases the point.
- A point that a person released is left alone for one hour.
- Drivers that cannot throttle: a digital point is shelved at once, which stops only its alarms. An analog
  point is only reported. The IEC 60870-5, OPC UA (Go), DNP3, Modbus, SunSpec, BACnet, S7, ADS, MQTT (Go), Sparkplug B, IEC 61850 and ICCP
  clients can throttle.
- When 2% of the points of a connection (and at least 5) are shelved, no more are shelved there, and the
  point `_System.AlarmAnalytics.ChatterBudget` alarms. Throttling goes on. So many points chattering
  together usually have one cause, such as a bad link.

**Protected points are only reported, never touched:** priority 0, protection events (`isEvent`), points
with a command, system points, inputs of calculations, soft-PLC projects and CIM-EMS bindings, and the
site's own list.

#### Operators

The page **Suppressed Points** of the AdminUI shows every suppressed point with its current state, and the
log. The point dialog of the viewers can shelve a point for a limited time, with a reason (right
`disableAlarms`; limiting only its traffic needs `controlScan` too). A point can be released there also when the
service is stopped.

**Scan off** (rights `disableAlarms` and `controlScan`) is for a point that is useless for days, such as one of equipment out of
service. Only a person can set it, for up to 90 days. The driver then sends nothing for the point, which
becomes invalid. It survives a restart of the driver and a takeover, and `autoCreateTags` creates no second
tag. At its end the point gets its current value: the newest one received meanwhile, or one read from the
device. Such points count as invalid in the health of their connection. The connections page shows how many
are off on purpose.

- An IEC 60870-5 point that sent nothing meanwhile and is not part of the general interrogation stays
  invalid until its next change.
- Displays show such a point as invalid, not as switched off.

The tab **Busiest** lists the points that the drivers wrote most often in the last minute. Many values with
few changes are repeated without need: set a deadband, or a slower scan. This list costs nothing in the
database: the drivers count and publish it with the state of their connection.

#### Policies

Edited in the same page by admins with the right `disableAlarms`. They are documents of the collection `alarmPolicies`. The first enabled one, by `order`, whose `match` accepts the
point applies. The service reads them every 30 s.

```json
{
  "name": "auxiliary digitals",
  "enabled": true,
  "order": 10,
  "match": { "group1": ["KAW2"], "tags": ["KAW2AUX*"], "types": ["digital"], "priorityMin": 3, "connections": [] },
  "mode": "enforce",
  "maxLevel": 2,
  "chatter": { "changes": 5, "analogChanges": 60, "windowSeconds": 60, "quietMinutes": 10 },
  "throttleSeconds": 10
}
```

An empty or missing condition accepts every point. `mode` is `off`, `observe` or `enforce`, and
`"maxLevel": 1` never disables alarms. The document with `"_id": "settings"` has the site settings:

```json
{ "_id": "settings", "protectedTags": ["KAW2TR*"], "protectForwarded": false, "budgetPercent": 2, "budgetPoints": 5 }
```

`protectForwarded` also protects the points sent to other control centres (`protocolDestinations`).

### Incidents

The mode **Incidents** of the Alarms Viewer shows a card for each incident:

```text
▼ KAW2 / TR1   Probable cause: Differential trip 87T   high
  17:31:03.412   150 alarms   6 active   142 not acknowledged
  Why: protection operated, first by 38 ms, upstream of 131 of 149 alarms
  Also possible: breaker 52-1 (medium)
  ▸ Protection 4   ▸ Breakers 7   ▸ Limits 96   ▸ Others 43
```

- An incident needs alarms of 5 points of the same area within seconds, one of them a protection operation
  or a breaker change, or of 15 points without these. Fewer alarms stay as rows. An operation also needs a second
  sign of a fault (protection, opened breaker, limit) or 6 points that change together, so that a breaker opened
  by an operator does not make an incident.
- The cause is an estimate, with a confidence. The card says why, and names up to two others.
- **Alarms of priority 0 always keep a row of their own above the cards**, and a card does not acknowledge
  them.
- Acknowledging a card acknowledges the alarms it was showing. Alarms that arrive at the same moment stay
  unacknowledged, and the card goes back to the top.
- An alarm that does not belong to the incident can be taken out. It does not come back.
- With many unrelated alarms at the same time the card warns that it may hold some of them.
- After a connection returns, the changes found by the interrogation make a card of their own, without a
  cause: their order says nothing.
- A user limited to some stations sees only the alarms and numbers of these. When the cause is elsewhere,
  the card says so without naming it.
- Without the service the viewer shows a warning and the plain list. Alarms, beep and the other modes never
  depend on it.

How close two points are comes from the best source that knows both:

| Source | What it needs | Result |
|---|---|---|
| CIM network | The CIM-EMS model and its measurement bindings | Best: joins stations and knows what feeds what |
| Equipment models | Models with `parent` | Good inside a station |
| `group1`, `group2`, `group3` | Nothing more | One incident per station |

Good event times from the devices matter more than the source. Without them the cause is a guess, and its
confidence says so.

### Sensor health

Once an hour the service calculates statistics of every supervised analog point from `hist`, keeps them for
60 days in the PostgreSQL table `analytics.signal_stats`, and compares each point with its own past.

| Finding | When | Check |
|---|---|---|
| **Noise** | Values lie more than 4 times farther from their neighbours than usual at that hour and level, for most of a day | Sensor, wiring, earthing |
| **Spikes** | More than 5 single values a day far from both neighbours, and 3 times the usual | Contacts, interference |
| **Clock** | Source time wrong by more than 2 s, always by about the same amount, for 2 hours | Clock and time synchronization of the device. One finding for a whole device |
| **Drift** | The difference to a reference moved and stays moved for 3 days. Needs a reference, see [Drift](#drift) | Calibration of the sensor and of its reference |

- A point needs 14 days with values before noise and spikes can be judged. A clock is judged at once.
- Noise that starts in several points of the same `group1` and `group2` together is taken for the process or the
  weather, and not reported.
- Hours in which a point was suppressed are left out.
- A finding never changes the quality or the alarms of a point.
- Sensors that stop changing are not looked for.

The **Sensor Health** page of AdminUI lists the findings with the trend behind each. Users with the right
_ackAlarms_ can accept a finding (known, waiting for repair) or ignore it, for some days or for ever, with a
note. A finding ends by itself a day after the fault is gone, a drift after two or three days.

#### Drift

A sensor that slowly loses its calibration cannot be told from a changing process by its own values. The
service compares it with a reference, stores the difference once an hour in `analytics.reference_stats`, and
judges the daily medians once a day. There are two kinds of references:

| Reference | How to get it | What is compared |
|---|---|---|
| State estimator | Nothing more when [CIM-EMS](../cim-ems/README.md) runs with its estimator | Every measurement with its estimated value |
| Second sensor | An [equipment model](../../.agents/skills/json-scada-data-modelling/SKILL.md) with a derived attribute marked `"residual": true` | Two sensors of the same quantity, or any expression that must stay constant |

```json
{ "name": "oil_difference", "unit": "°C", "expression": "oil_a - oil_b", "residual": true }
```

The checkbox for `residual` is in the attribute dialog of the Equipment Models page of AdminUI.

- It needs 14 days of differences. For the state estimator they start when the service starts. For an equipment
  model they are read from the history when the service starts for the first time, and otherwise from the
  day the model is deployed.
- The weeks of a fault that ended do not count as usual, so a sensor repaired late is not reported again. After a
  very long fault it needs 14 new days.
- **A drift points at the pair, not at one sensor:** the reference can be the wrong one.
- The state estimator takes part of an error for true, so the finding shows less than the real error. It also
  spreads the error to the measurements beside it. Only the strongest finding of a station is reported when
  several start in the same week.
- The smallest drift that counts is 0.5% of the usual value of the first attribute in the expression, or half
  of the declared deviation of the measurement, and 5 times the usual scatter of the days.
- When more than 5 differences (or 5% of them) move together, nothing is reported: the network model or the
  plant changed.

The first start works through the last 42 days of `hist`, at most one second in every five: minutes for a
small system, a few hours with 10,000 points. It also finds the faults of these weeks that began after the first
14 days. New statistics and
findings appear about 5 minutes after each full hour.

PostgreSQL needs the schema `analytics`. New installations and the upgrades of the Linux and Windows
installers create it. For another existing database, such as a Docker volume, run it once as `postgres`:

```bash
psql -h 127.0.0.1 -U postgres -d json_scada -f sql/analytics.sql
```

Without the schema the rest of the service works, and the page shows what is missing.

### Running it

```bash
cd src/alarm-analytics && go build -o ../../bin/alarm-analytics ./cmd/alarm-analytics
../../bin/alarm-analytics 1 1 ../../conf/json-scada.json
```

The installers register it as `alarm_analytics` (Windows: `JSON_SCADA_alarm_analytics`), started by
default (a Windows upgrade keeps the start mode of an existing service). The arguments are the instance number, the log level (0 to 3) and the configuration file. The PostgreSQL
server is `postgresqlConnectionString` of the configuration file, overridden by the usual `PG*` variables
([PostgreSQL connection settings](../../docs/postgresql_connection.md); default: `json_scada` at `127.0.0.1`). The service creates
its `protocolDriverInstances` document (`ALARM-ANALYTICS`), where its state is under `stats`: the delay of the
historian, the suppressed points, the incidents, the findings, how many points the topology sources know, and
the last errors.

## Logic

| Package | What it does |
|---|---|
| `internal/chatter` | Counts the changes of each point in a sliding minute, from `hist` rows. Decides the level: throttled (one value per 10 s), shelved (one per minute and no alarms), released after 10 quiet minutes. Protected points are only reported. `batches.sql` is the detection query. |
| [`jsscan`](../go-common/README.md) | The gate of the protocol drivers. The first change passes at once, the newest value is held and always sent when the interval ends. |
| `internal/correlator` | Groups alarms by closeness in time and in the topology, and proposes up to three causes with their reasons. |
| `internal/topology` | How close two points are: from `group1/2/3`, from an equipment model, or from a CIM network. |
| `internal/health` | The statistics of an hour (`hour.sql`, and the same in Go), what is usual for a point, and the detectors. `drift.go` judges the differences to a reference. |
| `internal/service`, `internal/store` | The three loops of the service and its reads and writes. After a restart the incidents are made again from the last 40 minutes of alarms, and the sensor health continues after its last complete hour. |

A point is protected when it has priority 0, is a protection event (`isEvent`), has a command, or is the
input of a calculation, a soft-PLC or a CIM-EMS binding.

## Simulator

A scenario is a seed plus a list of samples with an answer: which points chatter, which alarms belong to
which trip, and what caused it. The logic never reads the answer. Trips are computed from a network (what
loses supply when breakers open), never from the links the correlator uses.

Two sites are used, both read from the demo seed files in `demo-docker/`:

- `demo`: the points of the demo database with a small network written by hand, partly invented
  (`internal/sim/demo-network.json`).
- `svedala`: the CIM network of the CIM-EMS demo, with simulated protection, supply and communication
  points. The model is from the ReliCapGrid project, under CC BY-SA 4.0.

```bash
cd src/alarm-analytics
go run ./cmd/simrun list                     # the scenarios
go run ./cmd/simrun report                   # every scenario against the targets, a few minutes
go run ./cmd/simrun score --scenarios trip-two --seeds 50
go run ./cmd/simrun chatter --mode observe
go run ./cmd/simrun show --scenario trip-supply --topology cim --seed 3 --alarms
go run ./cmd/simrun tune                     # search better correlator weights
go run ./cmd/simrun health                   # sensor faults in 4,000 signals of 30 days, seconds
go run ./cmd/simrun drift reports.jsonl      # drift in the reports of the real state estimator
```

`report` ends with an error when a target fails. Some do, see [Known limits](#known-limits).

`tune` uses the `demo` site only, without the scenarios marked `[kept aside]` in `list`. Do not tune with
the default seeds of `report` (from 30001).

### The real chain

```bash
(cd ../benchmark && npm install)             # once: the MongoDB client
(cd ../process_pg_sql && npm install)        # once
node tools/run-chain.js --scenario trip-chatter --seed 3
```

Plays a scenario in real time, about 6 minutes, through the IEC 104 load generator, `iec104client`,
MongoDB, `cs_data_processor` (Go), `process_pg_sql` and TimescaleDB. It then compares `alarmsData`,
`hist`, the final values and the detection query with the memory model, which must agree. With `--service`
the service runs too and its incidents must be those of the memory model. `--kill` also kills it in the
middle of the storm. `JSALARM_SLOT=1`, `2`... lets a few runs go at once. Results and logs stay in `work/`.

```bash
(cd ../server_realtime_auth && npm install)  # once
node tools/run-scanoff.js
```

Stops the scan of two points with the code of the web server, restarts the driver, kills it so that a second
node takes over, and lets the points return. Fails if a value gets through, a tag is created again or the
current value does not come back. About 3 minutes.

### Load and failures

```bash
node tools/run-load.js                              # everything, about 13 minutes
node tools/run-load.js --parts enforce,expiry       # baseline, observe, enforce, expiry
node tools/run-load.js --parts enforce --queue      # with the source data queue
```

Runs the service on the same real chain with 10,000 analog points in the background. It compares the
latency with the service on and off, then lets 10 points change 50 times per second, first observed and
then enforced. It kills the driver and the service on the way, and checks the values, the alarms and the
release at the end. Run it on an idle machine: latency is part of the result.

Results on one development machine, 10,000 points, everything on the same host:

| Case | Latency p50 | p99 | mongod CPU |
|---|---|---|---|
| 1,000 values/s, service off / on (mean of 4) | 51 / 52 ms | 90 / 189 ms | 147 / 153% |
| 2,500 values/s, service off / on (mean of 4) | 254 / 242 ms | 540 / 554 ms | 203 / 205% |
| 2,000 values/s, nothing chattering | 134 ms | 420 ms | 191% |
| The same with 10 points at 50 changes/s, only observed | 11.7 s | 15.5 s | not comparable: the chain is saturated |
| The same, throttled | 93 ms | 171 ms | 220% |
| The same, shelved | 86 ms | 181 ms | 222% |

The differences between off and on are smaller than those between equal runs. The 1,000/s p99 with the
service on is one run of 424 ms. While nothing is wrong the service uses about 0.05% of a CPU core in
MongoDB, and it opens no change stream. About 12 s of the flood passed before the driver cut it. The
processor then needed 74 s to work through what was already waiting, because 2,000 values/s leave it little
spare capacity.

With the incidents added, 8 runs each at 1,000 values/s (medians, service off / on, other programs busy on the
machine): p50 54 / 53 ms, p99 106 / 140 ms, mongod CPU 132 / 128%. The p99 of single runs spread from 83 to
371 ms with the service off and from 79 to 1,020 ms with it on, so a small effect on the p99 is not excluded.
With 100,000 alarms in the database the idle service makes about 40 indexed reads and writes in 30 s.

### Long histories

```bash
node tools/load-signals.js --pairs 50 --days 30
```

Generates pairs of analog signals that measure the same quantity, some with added noise, spikes, a clock
error or a drift, loads them into the `hist` table and measures the query of the hourly statistics. The
answers are in `work/signals/answers.jsonl`.

`simrun health` scores the detectors on such signals in memory. Among them are healthy ones that look
suspicious: noisy weather, gusts, motor starts, reconnections and new points. A test of `internal/service`
plays 30 days hour by hour through PostgreSQL and checks that the statistics and findings are the same.

Result with seed 9001, never used for tuning (4,000 signals, 30 days):

| Fault | Found in 3 days | Median time | Smaller faults found |
|---|---|---|---|
| Clock, 5 s or more | 250 of 250 | 2 h | |
| Noise, 6 times the usual or more | 160 of 167 | 19 h | 9 of 83 (4 to 6 times) |
| Spikes, 10 a day or more | 197 of 197 | 9 h | 52 of 53 (fewer than 10 a day) |

There was no false finding in 2,133 healthy signal months. An earlier run with another seed had 1 in 3,200.

With 10,000 points of 60 values an hour, the statistics of an hour take about 3 s of queries in PostgreSQL,
spread over 15 to 20 s.

### Drift

`simrun health` also compares the two signals of each pair, as a residual attribute does:

| Drift | Found in 5 days | Median time |
|---|---|---|
| 1% of the value or more, growing slowly | 157 of 157 | 5 h after reaching 1% |
| Smaller at the end of the 30 days | 93 of 93 | |

The time counts from the moment the offset reaches 1%. There was no false drift among the healthy pairs.

For the state estimator, `drift_history.py` runs the real estimator of CIM-EMS on the Svedala network for
weeks, with changing loads, meter errors and chosen drifts, and `simrun drift` judges its reports:

```bash
cd src/cim-ems
python tools/drift_history.py reports.jsonl --days 50 --drift "STUPET CT12;STUPET_1_CT12;AL6;P=4@20"
cd ../alarm-analytics
go run ./cmd/simrun drift ../cim-ems/reports.jsonl
```

Result with 11 seeds, 5 random drifts of 2 to 4 times the declared deviation in each, 616 measurements and 50
days: 53 of 55 found, 4 to 9 days after their start, and 4 healthy measurements named wrongly. The two missed
ones were in a station with another drift. Weeks without a drift gave no finding.

The tools need Docker and Go. They use only their own containers, on loopback ports, and accept no server
address.

## Known limits

`simrun report` passes all 14 chatter cases and 75 of 120 incident cases (30 scenarios and sites, each with
four topology sources, 200 seeds). Where a target fails:

- **Flood of unrelated alarms** (60 per minute): only 26 to 60% of the alarm pairs in a card belong
  together, and false incidents appear. The cause is still among the three in 92 to 100% of the trips. The
  card warns.
- **Small trips** with fewer than 5 points in alarm stay as rows. About 3% of the larger ones also do.
- **Groups alone** cannot join stations: a trip that affects four stations gives up to four incidents. On the
  CIM demo network they also leave 13 to 31% of the pairs of one station outside. With the CIM model it is 4 to
  5% in ordinary trips, and up to 12% when the event times are poor.
- **Two trips less than about 2 seconds apart** on connected equipment can become one incident, with a CIM network
  only: 5 to 7 times in about 350 trips on Svedala. On demo it was none in 348
  trips, and 2 in 497 with the tuning seeds.
- **Noise below 6 times the usual** is mostly not found, and neither are faults without 14 good
  days before them in the history.
- **Several drifts at once in the same station** hide each other in the state estimator: one of them is
  reported, and sometimes a healthy neighbour.
- **A single point in gusty weather** can look like a noisy sensor when no other point of its group shows it.
- **A slow oscillation of an analog across a limit**, below 60 changes per minute, is not throttled.
- `hist` keeps one row per tag and millisecond. When the processor is behind, fast changes of one tag can
  be processed in the same millisecond and only one row stays, so the count can be a little low.
