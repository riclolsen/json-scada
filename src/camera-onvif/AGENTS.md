# DOX: src/camera-onvif — ONVIF Camera Control

## Purpose

Node.js protocol driver for ONVIF-compatible IP cameras and plain RTSP sources. Provides camera PTZ control (via commandsQueue tags like `$$CAM001$$relativeMove$$x`), periodic JPEG snapshot capture, and MPEG1/JSMpeg WebSocket streaming (RTSP → ffmpeg → WebSocket) for browser viewing.

## Ownership

- camera-onvif owns the ONVIF camera integration

## Local Contracts

- **Language:** Node.js 20.19.0 or newer
- **Main entry:** `index.js`
- **Structure:**
  - `index.js` — main application logic (Mongo reconnect loop, camera lifecycle with retry and stall watchdog, command handling with acks, snapshot fetch with basic/digest auth)
  - `stream-server.js` — per-connection ffmpeg process + `ws` WebSocket server broadcasting MPEG1-TS to JSMpeg clients (replaces the unmaintained node-rtsp-stream)
  - `camera-utils.js` — helpers for bind and ffmpeg options, URL credentials and basic/digest HTTP auth
  - `test/` — `node --test` suites: helpers, camera lifecycle (fake stream/camera, mocked timers), redundancy (several nodes on an in-memory instance collection), stream server with real ffmpeg (skipped when ffmpeg is missing)
  - `redundancy.js` — active/standby redundancy control derived from the other Node drivers' module, with conditional ownership updates (it no longer matches the `n8n-client` copy)
  - `app-defs.js` — driver name (`ONVIF`), env prefix (`JS_ONVIF_`), version
  - `load-config.js` — configuration loader
  - `simple-logger.js` — logging utility
  - `camera.html` — web-based camera viewer (JSMpeg player + PTZ controls; canonical copies in `src/AdminUI/public` and `src/AdminUI/dist` must be kept in sync)
  - `jsmpeg.min.js` — JSMPEG decoder for video streaming
  - `ffmpeg.exe` — FFmpeg bundled for Windows (Linux uses PATH; override with `JS_ONVIF_FFMPEG_PATH`)
  - `snapshots/` — runtime output folder for periodic snapshots (`<connection name>.jpg`)
- **Config:** `conf/json-scada.json` + `protocolDriverInstances`/`protocolConnections` collections (see README.md for all connection parameters)
- **Connection stats:** `stats.isConnected` = stream running and ffmpeg delivered video data within the stall timeout; the stream is torn down on any camera failure
- **Entry point:** `index.js` runs the driver only when executed directly (`require.main === module`); requiring it (tests) exposes the lifecycle functions without connecting to MongoDB
- **Lifecycle:** every start/stop increments `conn.generation`; an async start that finds another generation was superseded and must start nothing. Only the connection's current `StreamServer` may trigger a restart (stopped streams report their exit later)
- **WebSocket bind:** host and port from `ipAddressLocalBind` (`ip:port`, `[ipv6]:port`, bare port or `0.0.0.0` = all interfaces)
- **ffmpeg options:** `options` JSON = output options merged over the defaults (`null`/`false` removes one), `inputOptions` object = input options before `-i`
- **Redundancy ownership:** the active node refreshes its keep-alive with an update filtered on its own `activeNodeName`; a standby node takes over only with an update filtered on the owner and keep-alive it observed as stale, and becomes active only if that update matched. A node whose update matches nothing is inactive
- **Secrets in logs:** ffmpeg prints its input URL in errors; `StreamServer` redacts URL credentials and the connection password from every stderr line before logging or reporting it
- **Snapshots:** captures of a connection are serialized (`conn.snapshotQueue`; a periodic capture is skipped while one is pending) and published by temporary file + rename; the snapshot URI is set only by the current start attempt
- **Shutdown:** waits for the ffmpeg processes to exit (`stop()` promises, SIGKILL after the grace period) before exiting
- **HTTPS ONVIF endpoints:** `https://` device URLs use TLS (`useSecure`) with certificate verification

## Work Guidance

- Supports ONVIF Profile S cameras for PTZ control and media streaming; `rtsp://` endpoints are streaming-only (no PTZ/snapshots)
- Streams via `stream-server.js`: ffmpeg transcodes RTSP to MPEG1-TS pushed over a WebSocket per connection (address from `ipAddressLocalBind`); nginx templates proxy `/camNNN` → `127.0.0.1:9NNN`
- The ONVIF client serializes and escapes SOAP values. The driver maps flat command axes and coordinate spaces to the PTZ vector fields, with omitted move axes defaulting to zero
- PTZ commands mapped from commandsQueue tags; acks written back (`delivered`/`ack`/`resultDescription`)
- Supports multiple cameras simultaneously; only the redundancy-active node runs streams

## Verification

- `npm install` — dependencies install cleanly
- `npm test` — unit, lifecycle and stream server tests (ffmpeg on the PATH or `JS_ONVIF_FFMPEG_PATH` for the stream server tests)
- `node --check index.js` — syntax check
- Test with an ONVIF-compatible camera on the network (or any RTSP URL for the streaming path)
- Verify camera.html loads in browser and displays video
