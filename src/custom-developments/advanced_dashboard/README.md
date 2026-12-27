# Advanced Dashboard

Template of the [custom developments](../README.md), listed as *Real-time data visualization*. A read-only dashboard of the tags the user picks. It sends no commands and acknowledges no alarms.

## Views

- **Overview**: a tile for each tag with value, unit, quality, alarm state, time since the last update and the trend of the last hour; below, bars of the tags that share a unit, with their limits.
- **Trends**: 15 minutes to 7 days, or two dates. Drag across a chart to zoom. One cursor is shared by all charts (arrow keys also move it). Charts hold tags of the same unit and a similar level, each tag alone, or all together. The table below each chart is its legend, with minimum, time-weighted average and maximum. CSV export.
- **Gauges**: the scale comes from the alarm limits, or from the last hour when there are none. Digitals show their state text.
- **Table**: every tag with its state and limits, sortable. CSV export.
- **Alarms**: points of the whole system, or of one station, that are in alarm or not in their normal state. Read every 30 seconds while the tab is open.

Click a point in any view for its details. The tree finds stations, tags and descriptions; the server has no text search, so *Search all stations* reads the stations that were not opened yet. Tags without a station are added by typing their exact name.

The selection (60 tags at most), saved views, tab, interval and theme are kept in the browser. *Copy link* makes an address such as `?tag=KAW2P---2MVPP--AB&view=trends`; opening it does not replace the selection of whoever opens it.

## How it treats data

- The historian and the live feed hold changes only, so a value is drawn as a step until the next one. The value in effect before the period is read too: a steady tag still has a line.
- A value is never extended past the last successful read. When the server does not answer, the page says so, dims the values and stops the time axis.
- Values whose quality is not good are struck through, drawn as a dashed grey line and left out of the statistics.
- An empty result can mean no data or a failed read; the station list is read to tell them apart.
- The server returns at most 10,000 samples for each read. Longer periods take up to 5 reads; what is still missing is stated below the chart.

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
- `src/hooks/useRealtimePoints.ts`: one polling loop for all the views (`getPointsInfo` for new tags and every
  5 minutes, `getRealTimeData` otherwise). `src/hooks/useHistoricalData.ts`: history of a period
  (`getHistoricalData`), completed each minute with the new samples only.
- `src/lib/series.ts`, `src/lib/viz.ts`: pure functions for series, scales, limits, quality and formats, tested by
  `src/lib/lib.test.ts` (`npm test`). `src/lib/browser.ts`: storage, clipboard and downloads.
- `src/components/`: `DataVisualization.tsx` joins the views. `TrendChart.tsx` can be reused alone: it takes lines
  of samples and a period.
- `src/components/ui/`: small shared pieces and shadcn/ui primitives.
- `src/styles/globals.css`: the colours of both themes as CSS variables, used by Tailwind (`tailwind.config.mjs`)
  and by the charts.
