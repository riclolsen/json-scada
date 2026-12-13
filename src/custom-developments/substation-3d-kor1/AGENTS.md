# KOR1 3D substation

## Purpose

- Read-only Three.js operator view of the KOR1 one-line diagram.

## Ownership

- `src/station.js` owns the bay assignments, indications and power balance. `src/yard.js` owns physical geometry. `src/main.js` owns camera, overlays and polling.

## Local Contracts

- Use plain Three.js and the shared SCADA API copy. Vite bundles all assets under the app route.
- Preserve the P and T buses, transfer bay and AL-14 switch order (48, 50, bypass 46). Unknown data must never imply a switch position.

## Work Guidance

- Regenerate `src/points.json` with `npm run points` from the repository after changing the diagram or seed. Do not embed measurement values.

## Verification

- Run `npm ci`, `npm test` and `npm run build`. Check the camera presets, switch labels and loss of data in a WebGL 2 browser.
