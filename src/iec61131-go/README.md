# IEC 61131-3 Soft-PLC Driver (Go)

`iec61131-runtime` runs IEC 61131-3 programs inside {json:scada}. Each `protocolConnections`
document of protocol driver `IEC61131` is one PLC resource: a project of Structured Text (ST),
Ladder Diagram (LD), Function Block Diagram (FBD) and Sequential Function Chart (SFC) sources,
scanned cyclically by one or more tasks. The programs read {json:scada} tags as inputs, publish
their variables as supervised tags, take operator commands on setpoints, and can issue commands
to the tags of other drivers.

The execution engine is [nautilus](https://github.com/joyautomation/nautilus) (Apache-2.0),
embedded as a Go library and pinned to v0.23.2.

| Item | Value |
|---|---|
| Protocol driver | `IEC61131` |
| Binary | `bin/iec61131-runtime` (`iec61131-runtime.exe` on Windows) |
| Service (Supervisor / Windows) | `iec61131runtime` / `JSON_SCADA_iec61131runtime` |
| Environment prefix | `JS_IEC61131_` |

## Running

```
iec61131-runtime [instance] [logLevel] [configFile]
```

| Argument | Environment variable | Default |
|---|---|---|
| instance | `JS_IEC61131_INSTANCE` | 1 |
| logLevel | `JS_IEC61131_LOGLEVEL` | 1 |
| configFile | `JS_IEC61131_CONFIG_FILE`, then `JS_CONFIG_FILE` | `../conf/json-scada.json` |

Log levels: 0 minimum, 1 basic, 2 detailed, 3 debug. The engine's own messages are logged with the
prefix `nautilus -`.

The driver uses the usual `protocolDriverInstances` document (created on first start, with this
node active) and its redundancy: only the active node scans the logic, publishes outputs,
applies commands and creates tags. A standby node loads the project and stays ready; when it
takes over, it holds the first scan until its inputs have been read once (at most 2 s) and
continues from the retained state the active node saved.

## Connection configuration

The common keys (`protocolConnectionNumber`, `name`, `description`, `enabled`,
`commandsEnabled`, `protocolDriverInstanceNumber`) have their usual meaning. Connections enabled at
start run; disabling one later acts like `runMode` `stop` until it is enabled again (re-enabling
a connection disabled at start needs a driver restart). The driver keys:

| Key | Default | Meaning |
|---|---|---|
| `projectName` | (required) | Project to run. In MongoDB mode, the `name` of an `iec61131Projects` document; its deployed version runs. |
| `projectSource` | `mongodb` | `mongodb`: the deployed version in `iec61131Projects`. `file`: a project directory. |
| `projectDir` | `<conf>/iec61131/<projectName>` | Project directory in `file` mode; a relative path is relative to the directory of `json-scada.json`. |
| `runMode` | `run` | `run` or `stop`. In `stop` the logic does not scan, outputs keep their last values (marked invalid with `invalidateOutputsOnFault`) and commands are refused. |
| `scanPeriodMs` | 0 | Main task period override; 0 uses the project's `mainTask.scanMs`. |
| `inputReadTimeoutMs` | 0 | Deadline of the per-scan input read; 0 is 80 % of the scan, between 50 ms and 2 s. |
| `inputMaxAgeMs` | 0 | An input whose `timeTag` is older is Stale; 0 disables the check. |
| `invalidateOutputsOnFault` | true | While the logic faults or the PLC is stopped, the published tags are marked invalid. |
| `outputMinIntervalMs` | 0 | Minimum time between two publications of the same analog output; 0 publishes every change. |
| `autoCreateTags` | true | Create the supervised, command and diagnostic tags of the project (see [Tags](#tags)). |
| `allowPlcCommands` | false | Allow the logic to issue commands to other drivers' tags (see [PLC-issued commands](#plc-issued-commands)). |

The connection document is re-read every 2 s. A change of `projectName`, `projectSource`,
`projectDir`, `scanPeriodMs`, `inputReadTimeoutMs`, `inputMaxAgeMs` or `outputMinIntervalMs`
redeploys the project; the other keys apply without a redeploy (`autoCreateTags` at the next
deploy).

## Projects

A project is a manifest plus its sources:

```json
{
  "name": "pump_station",
  "description": "Duty pump with level hysteresis, interlocks and a start sequence",
  "mainTask": { "program": "main.st", "scanMs": 200 },
  "tasks": [
    { "name": "sequence", "program": "sequence.sfc", "scanMs": 500 }
  ],
  "inputs": [
    { "variable": "TankLevel", "tag": "PUMPST.TANK.LEVEL", "qualityVariable": "TankLevel_Bad" }
  ],
  "state": [
    { "variable": "StartLevel", "init": 60, "operatorWritable": true },
    { "variable": "PumpStarts", "init": 0, "retain": true }
  ],
  "commandOutputs": [
    { "variable": "PumpStartCmd", "commandTag": "PUMPST.PUMP1.START", "mode": "rising-edge", "minIntervalMs": 5000 }
  ]
}
```

- **Sources.** The language comes from the extension: `.st`, `.ld`, `.fbd`, `.sfc`. A source no
  task runs is a library (types, functions, function blocks) compiled before every program;
  LD, FBD and SFC libraries are translated to ST first. Instruction List is not supported.
- **Tasks.** `mainTask` and up to 15 more `tasks`, each running one `PROGRAM` every `scanMs`
  (10 ms to 1 h, default 100 ms). Tasks share the global variables.
- **Global variables** are the `VAR_EXTERNAL` declarations of the programs. A variable declared
  in several programs must have the same type in all of them.
- **`inputs`** bind a variable (a plain identifier) to a tag read every scan. `field` selects
  what is read: `value` (default), `valueString`, `valueJson`, `invalid`, `transient`, `alarmed`.
  `qualityVariable` names a BOOL set TRUE while the input is not good (tag missing, invalid, or
  older than `inputMaxAgeMs`).
- **`state`** gives a variable its initial value (`init`), keeps it across restarts and
  failovers (`retain`), or lets operators write it (`operatorWritable`: a setpoint, retained
  with the operator edits).
- **`commandOutputs`** turn a variable into commands to a command tag of another driver.
- **`tags`** set the name, description, unit, history and alarms of the tags of variables,
  members or elements (see [Tag properties and alarms](#tag-properties-and-alarms)).
- **`methods`** are operations started by a command (see [Methods](#methods)).

Limits: 500 sources, 4 MiB of source text, 16 tasks, 20000 inputs, 256 methods of up to 32
arguments.

Values follow the IEC types: integers are rounded half away from zero and clamped to their width
(a clamp is counted, or refused for a command), BOOL is any non-zero number, a STRING input reads
`valueString`. Inputs must be scalar variables. Structures and arrays are published whole as JSON
(`valueJson`), and a member can also have its own tag.

### Where projects live

- **MongoDB** (`projectSource: mongodb`): the `iec61131Projects` collection keeps a working copy
  (`version` increases on each save) and the `deployed` copy that runs, with its hash, time,
  author and comment. Every deploy is also kept in `iec61131ProjectHistory`, so a previous
  version can be deployed again. The driver polls the deployed hash every 2 s and redeploys on a
  change.
- **Files** (`projectSource: file`): a directory with `project.json` and the sources (when the
  manifest has no `sources` list, every file with a known extension is a source). A change is
  applied once the directory has been read twice with the same content, so a half-copied project
  is not deployed.

A project that does not compile is not deployed: the running version keeps running. Each
connection records the outcome of its last deploy in the project document (MongoDB mode), under
`deployStatus.c<connection number>_<node name>` (`version`, `hash`, `ok`, `diagnostics`, `at`);
a failure is also a `plc.deploy_failed` security event.

MongoDB projects are edited, checked, saved, deployed and rolled back in the Admin UI page
**PLC Programs** (`/plc-programs`, side-panel entry), or by AI assistants through the MCP server
tools `iec61131_*`. Saving keeps a project even when it does not compile; deploying needs a role
with the `iec61131Deploy` right. Users with that right but without admin rights use the same
page; the right gives full rights there: create, edit, check, save, delete, deploy and roll back.
`isAdmin` alone can do all of it except deploy and roll back.

### Command-line tools

```
iec61131-runtime check  (--dir D | --project P [--working] | --stdin) [--json] [--config F]
iec61131-runtime pull   --project P --dir D [--deployed] [--config F]
iec61131-runtime push   --dir D [--project P] [--deploy] [--comment C] [--user U] [--config F]
iec61131-runtime deploy --project P [--comment C] [--user U] [--config F]
iec61131-runtime version
```

- `check` compiles a project and lists its global variables and diagnostics (with `--json`, the
  format the Admin UI uses; `--stdin` reads the project as JSON with its `sources`). Exit code 0
  when the project has no errors, 1 otherwise.
- `pull` writes a project from MongoDB to a directory; `push` saves a directory as the new
  working version and, with `--deploy`, deploys it; `deploy` deploys the working version. Both
  deploy only the version they checked: a project saved again in between is not deployed.

Example: `iec61131-runtime push --dir examples/pump_station --deploy --comment "first version"`.

## Tags

With `autoCreateTags`, the driver creates (on the active node, at deploy) tags named
`<connection name>.<variable>`, with `protocolSourceConnectionNumber` set to the connection and
`protocolSourceObjectAddress` set to the variable path:

- a supervised tag for every global that is not an input or a function block instance (BOOL:
  `digital`, STRING: `string`, structures and arrays: `json`, numbers and TIME: `analog`);
- a command tag `<connection name>.<variable>.CMD` for every scalar `operatorWritable` variable,
  linked to its supervised tag;
- the diagnostic tags `$running`, `$faulting`, `$leading`, `$scanCount`, `$scanAvgMs`,
  `$scanMaxMs`, `$readMs`, `$execUs`, `$writeMs`, `$lateScans`, `$overruns`, `$ioErrors`,
  `$logicErrors`, `$divZero`, `$inputsBad`, `$deployedVersion` (written every 5 s).

Existing tags are changed only by the `tags` and `methods` sections. Tags can also be created
by hand: any tag of the connection
whose `protocolSourceObjectAddress` is a variable path (`Var`, `Fb.Member`, `Arr[2]`) publishes
that variable (supervised origin) or commands it (command origin). Bindings are re-read every
30 s, so renamed, added or deleted tags are picked up without a redeploy.

Outputs are written as `sourceDataUpdate` documents when their value changes (no source
timestamp, so digital changes are not recorded as SOE). An output that did not change for 5
minutes is written again, unchanged, so it does not expire: created supervised tags get an
`invalidDetectTimeout` of 900 s (three refresh periods, or three scans when the scan is slower).

### Tag properties and alarms

The `tags` section gives the tag of a variable, a structure member (`Tank.Level`) or an array
element (`Values[2]`) properties owned by the project. At every deploy (active node), the driver
writes the declared fields to the tag; fields an entry leaves out are not touched. With
`autoCreateTags`, a tag is created for each member or element named here too.

```json
{
  "tags": [
    {
      "variable": "Tank.Level", "tag": "TANK1.LEVEL", "group1": "TANK1", "description": "Tank level",
      "unit": "%", "priority": 2,
      "alarm": { "hi": 80, "hihi": 95, "lo": 5, "hysteresis": 1 }
    },
    {
      "variable": "HighLevel", "tag": "TANK1.HIGH", "group1": "TANK1", "description": "Tank high level",
      "stateTextTrue": "HIGH", "stateTextFalse": "NORMAL",
      "alarm": { "state": "on", "text": "High level", "normalText": "Level normal" }
    },
    { "variable": "Cleanings", "tag": "TANK1.CLEANINGS", "historize": false }
  ]
}
```

- `tag` renames the tag (default `<connection name>.<variable>`); the rename is skipped, and
  logged, when another tag has that name. Tag names must be unique in the project.
- `group1` (default: the connection name), `group2`, `group3` and `description` make the tag
  description (`group1~group2~group3~description`) and `ungroupedDescription`; `unit`,
  `priority` (0 to 9), `stateTextTrue` and `stateTextFalse` are copied as they are.
- `historize: false` sets `historianPeriod` -1 (no history); `true` sets 0.
- `alarm` of a BOOL: `state` is when the change alarms: `on` (TRUE, the default), `off`
  (FALSE), `change` (both), `rising` (an event on TRUE) or `none` (no alarm, `alarmDisabled`
  TRUE). `text` and `normalText` are the event texts of the alarm and normal states.
- `alarm` of a number or TIME: the limits `hi`, `hihi`, `hihihi`, `lo`, `lolo`, `lololo`
  (non-decreasing from `lololo` to `hihihi`; a limit left out is disabled) and `hysteresis`
  (default 0). The data processor raises the limit alarms.
- An entry has either a digital `state` or limits, not both. The variable must not be an
  input or a function block instance.

## Operator commands

A command to a command tag of the connection writes the variable named by its
`protocolSourceObjectAddress`. It is applied only if, in this order: it is not expired (10 s), the
connection is enabled with `commandsEnabled`, the PLC is in `run`, the project is running, it does not use
SBO, the variable is `operatorWritable`, and the value fits the type. Otherwise it is cancelled
with one of these `cancelReason`s: `expired`, `commands disabled`, `PLC in STOP`,
`PLC not running`, `SBO not supported`, `unknown or read-only variable`,
`invalid value: ...` (a `cmd.rejected` security event is also written, throttled).

An accepted command is acknowledged after the next scan has run with the new value
(`resultDescription` `applied at scan N`). If the PLC stops, the project is redeployed or no scan
runs within two scan periods plus 2 s, the command is acknowledged negatively (`written, but ...`):
the value may have been written, but no scan confirmed it. A BOOL command with a
`protocolSourceCommandDuration` is a pulse: the variable returns to FALSE after that duration (at
least two scans). The writer (`user:<name>@<ip>`) is kept with the retained setpoint.

## Methods

A method is an operation the logic runs on request, with the PLCopen handshake: the driver sets
an `Execute` BOOL, and the logic reports `Done`, `Busy` and `Error`:

```json
{
  "methods": [
    {
      "name": "Clean", "description": "Drain the tank for Clean_Seconds",
      "execute": "Clean_Execute", "args": ["Clean_Seconds", "Clean_Rinse"],
      "done": "Clean_Done", "busy": "Clean_Busy", "error": "Clean_Error",
      "errorId": "Clean_ErrorID", "timeoutMs": 120000
    }
  ]
}
```

- Each method is started by commands to the command tag `<connection name>.<name>` with
  `protocolSourceObjectAddress` `method:<name>` (created with `autoCreateTags`, linked to the
  `busy` or `done` tag). The name is a plain identifier and may not be a global variable name.
- `execute` and `done`, `busy`, `error` are BOOL globals; `errorId` is a scalar. Only `execute`
  is required. `args` are scalar globals written with `Execute` in the same scan. The command
  value goes to the first argument; a JSON object in `valueString` (for example
  `{"Clean_Seconds": 20, "Clean_Rinse": true}`) sets the arguments by name, ignoring case.
- A command first passes the checks of [operator commands](#operator-commands), then is
  refused (cancelled) with `unknown method`, `method busy` (started and not finished, or
  `Execute` or `Busy` TRUE), `method not reset (done or error still TRUE)` or
  `invalid value: ...` (an unknown argument, a value out of range, or a `valueString` that is
  not a JSON object).
- An accepted command is acknowledged when `Done` goes TRUE (`done at scan N`), or negatively
  when `Error` goes TRUE (`error <errorId>`), on `timeout` (`timeoutMs`, default 30 s, 100 ms
  to 24 h), `project redeployed` or `PLC stopped`. A method without `done` is acknowledged once
  a scan has run with `Execute` TRUE (`executed at scan N`). `Execute` is then reset to FALSE,
  and the logic should clear `Done` and `Error` on its falling edge.

`examples/tank_cleaning` has a method, tag properties and alarms. `examples/level_control` is a
complete demo (PID loop, simulated tank, alarms, two methods, setup script and the display
`svg/plc_level_control.svg`); see its [README](examples/level_control/README.md).

## PLC-issued commands

Each `commandOutputs` entry issues commands to a `command` origin tag of any driver, the way the
HMI does (`commandsQueue`, originator `IEC61131|<connection number>`):

- `mode: rising-edge` (default): a BOOL variable going TRUE issues the command with value 1
  (or `value`, when given); `mode: change`: every change issues the new value.
- `minIntervalMs` is the minimum time between two commands of the same entry; tags with
  `commandBlocked` are refused.
- Nothing is issued unless the connection has `allowPlcCommands`, the PLC runs and the node is
  active.
- When the program declares them, the BOOL variables `<variable>__Delivered`, `<variable>__Ack`
  and `<variable>__Failed` report the outcome of the latest command (failed: cancelled, refused,
  negative acknowledgement, or no outcome in 30 s).

## Statistics

`stats` of the connection document (every 5 s) holds the scan counters (`scanCount`,
`scanTargetMs`, `scanAvgMs`, `scanMaxMs`, `jitterMs`, `lateScans`, `overruns`), the I/O times
(`readMs`, `execUs`, `writeMs`), the I/O counters (`inputsBound`, `inputsBad`, `inputsUnresolved`,
`inputClamps`, `outputsPublished`, `outputWriteErrors`, `ioErrors`, `lastIOError`), the logic
counters (`logicErrors`, `divZero`, `faulting`, `lastError`), the commands
(`commandsApplied`, `commandsRejected`, `plcCommandsIssued`, `plcCommandsAcked`,
`plcCommandsFailed`, `plcCommandsRefused`, `plcCommandsDropped`), `retainErrors`, `runMode`,
`leading`, `projectName`, `deployedVersion` and `deployedHash`. `isConnected` is TRUE while the
project scans with good I/O and no fault.

## Security events

`plc.deployed`, `plc.deploy_failed`, `plc.mode_changed`, `plc.fault` (the logic started
faulting), `cmd.rejected`, written to `secEvents`
with protocol `iec61131`.

## Build

```
cd src/iec61131-go
go build -ldflags="-s -w" -o ../../bin/iec61131-runtime ./cmd/iec61131runtime
```

## Testing

```
go test ./...
```

The MongoDB integration tests in `internal/itest` run when `JS_TEST_MONGO_URI` names a
disposable replica set (see the package comment); without it they are skipped.
