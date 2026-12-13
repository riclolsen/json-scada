# KOR1 3D substation

Read-only Three.js view of the [KOR1 one-line diagram](../../../svg/kor1.svg). The yard represents electrical connectivity. Equipment dimensions, spacing and orientation are illustrative. The diagram provides no surveyed site geometry.

## Run

With Node.js 22.23.4 or newer, run `npm ci` and `npm run build` here. Restart `server_realtime_auth` after the first build, sign in and open **Custom Developments → KOR1 · 3D Substation** or `/custom-developments/substation-3d-kor1/`. The browser needs WebGL 2. All assets are served locally.

## Operator view

- Orbit by dragging, pan by right-dragging, and scroll to zoom. Choose a preset or reset the current camera. **Labels** hides and restores callouts.
- Choose **Switchgear** for device numbers and positions. Select a label for readings, switch states and protection details. Hover a detail row for its tag. **Station data** includes the SVG power balance and a list of bays. Escape closes the panel.
- Green means closed or ON, amber means open or OFF, and gray means unknown. A red marker flags an operated protection or locked CDC indication. Copper and cyan identify voltage levels only. No energized state is inferred. On narrow screens, select the bay to see its full measurements.
- The timestamp is the browser's last successful read time. The signed-in user's access applies. Partial reads show a count of good points. Missing or bad values show a dash and unknown positions have no blade. The app never substitutes sample telemetry or sends commands.

## Maintain the mapping

Run `npm test` from a repository checkout. After a diagram or seed change, run `npm run points` to regenerate the point metadata from the SVG and demo seed. Review the bay assignments in `src/station.js` and the physical branches in `src/yard.js` separately. The generator does not infer wiring.
