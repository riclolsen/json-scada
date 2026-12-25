# DOX: src/uns-publisher — MQTT Unified Namespace Publisher

## Purpose

Node.js driver (`MQTT-UNS`, service `unspublisher`) that publishes the assets of deployed equipment models to an MQTT broker. The [README](README.md) owns the topic, message, settings and delivery contract.

## Ownership

- Owns the topic tree, messages, offline storage and MQTT session.
- The model format, validation and views belong to [mcp-json-scada-db](../mcp-json-scada-db/AGENTS.md); the settings dialog to [AdminUI](../AdminUI/AGENTS.md); invalidation in PostgreSQL to [cs_data_processor](../cs_data_processor/AGENTS.md) and its [Go port](../cs_data_processor-go/AGENTS.md).

## Local Contracts

- **No load on MongoDB:** no change streams and no access to `realtimeData`. Only `protocolConnections` and `protocolDriverInstances` are used. Values come from PostgreSQL.
- **Publish only:** never subscribe to or act on command or setpoint topics. Subscriptions are limited to its own `status` and, after connecting, the `meta` topics.
- **Entry:** `node index.js [instance] [logLevel] [configFile]`, environment prefix `JS_MQTTUNS_`.
- `lib/topics.js`: topic rules shared with `src/mcp-json-scada-db/src/jsonscada/data-model.ts`; `test/topic-rules.test.js` compares them. `unsPublisher.js` in the AdminUI has a display copy.
- `lib/options.js`: options and defaults. The AdminUI (`src/AdminUI/src/lib/unsPublisher.js`) repeats the defaults: change both. TLS verification may be turned off only by `useSecurity` with `chainValidation: false`.
- `lib/model-registry.js`: deployed models to assets and topics. A topic claimed twice is published by neither asset.
- `lib/poller.js`: one read-only transaction per cycle, one savepoint per model so that a broken view stops only its own model.
- `lib/quality.js`, `lib/rbe.js`, `lib/payloads.js`: pure functions. Values come from the view; quality comes from the point.
- `lib/publisher.js`: session order is `online`, replay, snapshot, live. Unconfirmed QoS 0 messages are kept until a ping answer and replayed if the connection ends: delivery is at least once.
- `lib/spool.js`: segment files, oldest dropped first.
- Retained topics are cleared only when `meta.publisher` is this publisher, all models were read and PostgreSQL is available.
- Both redundant nodes use the same client ID.
- **Connection stats:** `stats.isConnected` = the MQTT session is up; false after a clean stop.

## Work Guidance

- Keep idle cycles cheap: read changed tags by `time_tag`, not whole views.
- Topic, message or default changes also update the README, the MCP data model tools and the AdminUI.

## Verification

- `npm test` — no services needed. `topic-rules.test.js` needs the built `src/mcp-json-scada-db/dist`.
- Before a release, test against a broker: broker and PostgreSQL outages, restart, takeover and asset rename.
