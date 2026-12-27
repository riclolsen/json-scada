# Level control 3D

## Purpose

- Three.js plant room of the `level_control` soft-PLC demo: live process, panel controls and a live explanation of the PID loop.

## Ownership

- `src/process.js` owns tags, control definitions, interlocks, alarms and the loop explanation, without rendering.
- `src/plant.js` owns the hall, tank, piping, cutaway and flow. `src/stations.js` owns both panels and their controls. `src/materials.js` owns textures and displays. `src/main.js` owns camera, input, commands, polling and overlays.

## Local Contracts

- Use plain Three.js and the shared SCADA API copy. Vite bundles all assets under the app route. Draw textures in code, without image files.
- A control only prepares a value. Send commands only from `execute()`, after EXECUTE, Execute or Enter, and report the acknowledgement. The interlocks in `blocked()` help the operator. The PLC keeps the final decision.
- Unknown data must never look like a value: dashes on displays, no water in the tank, centered switches.
- Give each 3D control a keyboard proxy in `#keys`.
- The PLC publishes only OUT. The explanation takes P from the readings and the rest as I (+ D). Keep `RATE` equal to `PctPerM3h` in `main.st`.

## Work Guidance

- Tags, commands and limits follow [the PLC project](../../iec61131-go/examples/level_control/README.md) and the connection name `LEVELDEMO`. Change `process.js` with them.
- Shadows are drawn once. Set `renderer.shadowMap.needsUpdate` after moving a large object.

## Verification

- Run `npm ci`, `npm test` and `npm run build`. The tests compare tags, commands, limits and `RATE` with the PLC project.
- Check the camera views, a command, a refused command and loss of data in a WebGL 2 browser.
