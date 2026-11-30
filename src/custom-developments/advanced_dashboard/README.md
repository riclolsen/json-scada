# Advanced Dashboard

Template of the [custom developments](../README.md). A read-only dashboard: station list (`StationList.tsx`, from `getGroup1List` and `getRealtimeFilteredData`), point chips and statistics (`PointChips.tsx`, `PointStats.tsx`), real-time bar graph and arc gauge (`RealTimeBarGraph.tsx`, `RealTimeArcGauge.tsx`) and a historical plot (`HistoricalDataPlot.tsx`, `hooks/useHistoricalData.ts`, from `getHistoricalData`); `hooks/useRealtimePoints.ts` polls `getRealTimeData`.

## Run and build

- Needs Node.js 22.23.4 or newer; run `npm ci` once.
- `npm run dev` starts the Astro dev server under `/custom-developments/advanced_dashboard/` (the site `base`
  comes from the folder name, `http://localhost:4321/custom-developments/advanced_dashboard/`). The app reads
  data with same-origin `fetch('/Invoke/')` calls that need the sign-in cookie of
  `server_realtime_auth`, so the dev server only shows data when it is reached through the same
  origin (for example a reverse proxy in front of both). Without that, the API calls fail.
- `npm run build` runs `astro check` (a TypeScript or Astro error fails the build) and then
  `astro build`; the result in `dist/` is served by the realtime server. A new app needs one restart
  of the realtime server to create its route; see the [folder README](../README.md).

## Layout

- `src/pages/index.astro`, `src/layouts/Layout.astro`: the page shell.
- `src/lib/scadaOpcApi.ts`: the only data access (identical in every template; do not edit it in
  one template only).
- `src/components/`: React components (`.tsx`); `src/components/ui/` holds shadcn/ui primitives.
- `src/styles/globals.css`: Tailwind styles.
