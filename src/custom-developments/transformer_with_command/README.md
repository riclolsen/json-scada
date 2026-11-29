# Transformer With Command

Template of the [custom developments](../README.md). A transformer view with operator actions: a diagram and card of the transformer (`TransformerDiagram.tsx`, `TransformerCard.tsx`), a bar graph, an events grid (`EventsGrid.tsx`, from `getSoeData`) and commands sent with `issueCommand` whose result is polled with `getCommandAckStatus`. The user needs a role that allows commands.

## Run and build

- Needs Node.js 22.23.4 or newer; run `npm ci` once.
- `npm run dev` starts the Astro dev server under `/custom-developments/transformer_with_command/` (the site `base`
  comes from the folder name, `http://localhost:4321/custom-developments/transformer_with_command/`). The app reads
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
