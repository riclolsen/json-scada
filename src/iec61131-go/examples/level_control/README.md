# Level control demo (IEC61131)

A complete soft-PLC demo: the PID loop LIC-101 holds the level of a simulated tank TK-101 by
moving the inlet valve FV-101, while the outlet pump P-102 draws the operator's demand. It shows
calculated tags, project-declared tag properties and alarms, operator setpoints, methods started
by commands, and a display.

| File | Content |
|---|---|
| `main.st` | Process simulation, LIC-101, pump trip, the `Ramp` and `ResetTrip` methods |
| `pid.st` | `PID_LOOP` function block (library): PID with derivative on the measurement, anti-windup, bumpless manual/auto |
| `project.json` | Main task (200 ms), initial and retained values, setpoints, `tags` (names, units, alarms), `methods` |
| `setup-demo.js` | Creates the IEC61131 driver instance 1 and the connection 61131 `LEVELDEMO` |
| [`svg/plc_level_control.svg`](../../../../svg/plc_level_control.svg) | Display: process, faceplate, alarms, method buttons, trend |
| [`level-control-3d`](../../../custom-developments/level-control-3d/README.md) | Custom development: the same process as a 3D plant room with working panel controls and a live explanation of the loop |

## Install

The all-in-one Docker image already ships this demo: the demo seed (`mongo_seed/init-demo.sh`) creates the instance and the connection and deploys the project, and the process manager starts the driver. Skip the steps below there.

1. Create the driver instance and the connection (run again safely; edit `CONNECTION_NUMBER` in
   the script if 61131 is taken):

   ```
   mongosh "mongodb://127.0.0.1:27017/json_scada" src/iec61131-go/examples/level_control/setup-demo.js
   ```

2. Save and deploy the project in MongoDB (from the json-scada directory):

   ```
   bin/iec61131-runtime push --dir src/iec61131-go/examples/level_control --deploy --comment "level control demo" --config conf/json-scada.json
   ```

   Or create the project `level_control` in the Admin UI page **PLC Programs** (`/plc-programs`), with the
   files of this directory, then save and deploy it.

3. Start the driver: Supervisor program `iec61131runtime` (Linux), Windows service
   `JSON_SCADA_iec61131runtime`, or `bin/iec61131-runtime 1 1 conf/json-scada.json`. The data
   processor (`cs_data_processor`) must run for the alarms.

The driver takes over the new instance within about 30 s, creates the tags (`TK101.LEVEL`,
`LIC101.SP`, `P102.TRIP`, ... and `LEVELDEMO.*`) and starts the scan. The display
`plc_level_control` is in the Display Viewer list.

## Things to try

All changes are commands: click a value or button on the display, then **Command**.

- **Setpoint** (`LIC101.SP`, blue box): the level follows in about 40 s without overshoot.
- **Mode** (`LIC101.AUTO`) to MAN, then **Manual output** (`LIC101.MANOUT`): the valve follows the
  manual output; back to AUTO without a bump.
- **Demand** (`FI102.DEMAND`) and **DISTURBANCE** (`FI102.DIST`, ±25 m³/h sine, 60 s period): the
  controller compensates.
- **Kp, Ti, Td**: retuning, retained across restarts.
- **RAMP SETPOINT**: the `Ramp` method; the command value is the target level, the ramp takes
  **Ramp time** (`LIC101.RAMP_TIME`). The command is acknowledged when the ramp ends; it is
  refused with `error 1` in manual, `error 2` for a target outside 0 to 100, `error 3` for a ramp
  time outside 1 to 600 s, `error 4` when the mode goes to manual during the ramp, and with
  `method busy` while a ramp runs. Another client can set both arguments with `valueString`
  `{"Ramp_Target": 70, "Ramp_Seconds": 20}`.
- **Pump trip**: in MAN, set the manual output to 0. The level falls, the L and LL alarms come
  up, and at 5 % the pump trips (`P102.TRIP` alarm). **RESET TRIP** (the `ResetTrip` method) is
  refused with `error 1` while the level is below 10 %; raise the manual output, wait, and reset.
- **LEVEL DEVIATION**: the alarm `LIC101.DEVALM` comes up when the level stays 10 % away from the
  setpoint for 30 s in auto (for example after a large setpoint step with a low Kp).

Level alarm limits: HH 95, H 85, L 20, LL 10 % (hysteresis 1 %).

## Remove

Delete the connection `LEVELDEMO` (its tags with it) in the Admin UI, and the project
`level_control` in **PLC Programs**.
