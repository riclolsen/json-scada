# DOX: src/custom-developments — Custom Development Apps

## Purpose

Web apps (dashboards, equipment faceplates, special views) served by `server_realtime_auth` under `/custom-developments/<folder>/` and listed in the AdminUI under Custom Developments, plus the example templates users copy to build their own.

## Ownership

- custom-developments owns the templates `advanced_dashboard`, `transformer_with_command` and the user guide `README.md`
- Serving and routing are owned by `server_realtime_auth` (`app/routes/user.routes.js`); the development guide and checks served to AI assistants by `mcp-json-scada-db` (`jsonscada/custom-dev.ts`, `tools/custom-dev.ts`)

## Local Contracts

- Each app is one folder; the folder name is the URL. A folder is routed when it has `dist/index.html` (or a plain `index.html`); routes are created when `server_realtime_auth` starts. Apps and their list are served to signed-in users only (no session: redirect to `/login`)
- Templates use Astro 7, React 19, Tailwind CSS 4 and shadcn/ui with TypeScript. Building requires Node.js 22.23.4 or newer. `astro.config.mjs` derives `base: /custom-developments/<folder>` from the folder name: keep that, so a copied template needs no config change
- `advanced_dashboard` has no chart library: `TrendChart.tsx` draws step lines from the pure functions of `src/lib/series.ts` and `src/lib/viz.ts`. Never join samples with slopes, share an axis between units, show a failed read as "no alarms", or extend a value past the last successful read
- Data goes only through `src/lib/scadaOpcApi.ts` (same-origin `fetch('/Invoke/')` with the login cookie; the user's role rights apply). `subscribeRealtimeData` is the optional push alternative over the `/Invoke/display` WebSocket: keep the polling functions, which the templates use. Every app holds an identical copy: change it in all shipped apps at once. The MCP server parses its exported functions, JSDoc, data interfaces, `OpcStatusCodes` and `OpcAcknowledge` at request time and compares each app's copy with the templates'
- The AdminUI lists each app with the `<title>` and `<meta name="description">` of its built `index.html`: give every app a real title and description (the Astro placeholder `Astro description` is not shown)
- Astro template components that call the API mount with `client:only="react"`
- The installers ship the templates and the KOR1 and level control 3D apps without `node_modules` (built `dist` included)

## Work Guidance

- Keep `@types/node` on the oldest supported Node.js major, and use a TypeScript version supported by `@astrojs/check`
- Keep `README.md` (user workflow and API list) consistent with `scadaOpcApi.ts` and the MCP guide `CUSTOM_DEV_GUIDE`
- Commands in templates follow the `transformer_with_command` flow: `issueCommand`, then poll `getCommandAckStatus` until Good/Bad or a timeout

## Verification

- `npm install` and `npm run build` in a template (`astro check` then `astro build`)
- `npm test` in `advanced_dashboard` (series, scales, limits, grouping)
- `JS_TEST_MONGO_URI=<disposable replica set> node --test --test-name-pattern=custom app/services/display-stream.test.js` in `server_realtime_auth` runs `subscribeRealtimeData` against the real WebSocket service
- MCP `check_custom_developments` (all apps, then `name` for referenced tags): templates served, no issues

## Child DOX Index

- `substation-3d-kor1/AGENTS.md` — read-only Three.js yard, KOR1 diagram mapping and live overlays.
- `level-control-3d/AGENTS.md` — Three.js plant room of the LIC-101 soft-PLC demo with working panel controls and an explanation of the loop.
