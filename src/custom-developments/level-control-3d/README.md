# Level control 3D

3D plant room of the [level control soft-PLC demo](../../iec61131-go/examples/level_control/README.md). It shows the same process as the display [plc_level_control.svg](../../../svg/plc_level_control.svg): tank TK-101, inlet valve FV-101, outlet pump P-102 and controller LIC-101. The tank has the 2 m³ of the simulation. Other dimensions are illustrative.

## Run

The demo PLC must run (connection `LEVELDEMO`). With Node.js 22.23.4 or newer, run `npm ci` and `npm run build` here. Restart `server_realtime_auth` after the first build, sign in and open **Custom Developments → TK-101 · 3D Level Control** or `/custom-developments/level-control-3d/`. The browser needs WebGL 2.

## See how the loop works

**How it works** turns the explanation on and off.

- The pipes become transparent. The arrows inside follow the measured flow and stop without flow.
- The valve shows air (green) lifting the diaphragm against the spring, and the plug leaving its seat. The pump shows its impeller.
- Blue pulses carry the level from LT-101 to the controller. Green pulses carry the output from the controller to the valve.
- The side panel follows the loop in five steps with live numbers: measure, compare, calculate, act, process reacts. Select a step title to go there.

The PLC publishes the controller output, not its terms. The panel calculates P as Kp × error, and shows the rest of the output as I (I + D when Td is not 0).

## Operate

Drag to orbit, right-drag to pan, scroll to zoom. Select equipment, a label or a view button to go there.

| Control | Where | Use |
|---|---|---|
| Setpoint, manual output, ramp target and time, Kp, Ti, Td | LIC-101 panel | Scroll over the wheel, drag it, or click its upper or lower half. Shift makes 10 steps |
| MAN / AUTO | LIC-101 panel | Click the switch |
| START RAMP | LIC-101 panel | Ramps the setpoint to the ramp target in the ramp time |
| Pump enable, trip reset, demand, disturbance | Pump station | Click, or scroll the demand wheel |

Every change is only prepared, shown in amber. Press **EXECUTE** on the panel, **Execute** in the bar, or Enter to send it. **CANCEL** or Escape drops it, as does a minute without a decision. The frame of the control turns blue while the command waits, then green (done) or red (refused or not confirmed).

With the keyboard, Tab moves through the controls, the arrow keys and Page Up/Down turn a wheel, and Space or Enter operates a switch.

The rights of the signed-in user apply to all commands. The app also blocks commands that make no sense now, for example the manual output in AUTO.

Invalid or missing readings show as dashes, and the tank shows **LEVEL UNKNOWN**. The alarm windows compare the level with the limits of the PLC project (HH 95, H 85, L 20, LL 10 %).

## Try it

- Change the setpoint and watch steps 2 to 5: the valve opens, the inlet flow exceeds the outlet flow and the level rises.
- Change the demand or switch the disturbance on. The controller moves the valve to keep the level.
- Switch to MAN and set the manual output to 0. The level falls until the pump trips at 5 %. To recover, raise the output, wait for 10 % and reset the trip.
