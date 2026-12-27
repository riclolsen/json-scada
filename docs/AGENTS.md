# DOX: docs — Documentation

## Purpose

Project documentation: installation guides, architecture descriptions, schema documentation, developer guides, integration guides, and report generator docs.

## Ownership

- docs owns all project documentation files
- Each src component's `README.md` is owned by that component

## Local Contracts

- Markdown (`.md`) format for all docs
- Architecture diagrams in PlantUML (`.txt`) and Draw.io (`.drawio`) formats
- PNG images for rendered diagrams
- Key documents:
  - `install.md` — installation guide (primary)
  - `docker_image.md` — single-container demo and three-node Swarm deployment, including MongoDB bootstrap, SCADA redundancy and failover verification
  - `build_windows.md` — Windows build toolchain and installer build
  - `schema.md` — MongoDB/PostgreSQL schema documentation
  - `postgresql_connection.md` — shared historian connection setting, precedence, and what does not read it
  - `DEVELOPER_GUIDE.md` — protocol driver development guide
  - `nodered-integration.md` — Node-RED integration guide
  - `n8n-integration.md` — n8n integration guide
  - `report_generators.md` — report generation docs
  - `JSON-SCADA_Arquitecture.txt` — PlantUML architecture diagram
  - `JSON-SCADA_ARCHITECTURE.drawio` — Draw.io architecture diagram
  - `JSON-SCADA_Connections.drawio` — Connections diagram
  - `JSON-SCADA_ARCHITECTURE.png`, `JSON-SCADA_Connections.png` — rendered diagrams (regenerate from the `.drawio` files)
  - `screenshots/` — Admin UI and display screenshots used by the README and guides
  - `sync-index.mjs` — regenerates root `index.md` from `README.md` and validates their links/anchors
  - `check-links.mjs` — checks relative links and `#anchors` in all tracked Markdown against the committed tree

## Work Guidance

- In the three-node Swarm guide, each host owns a `json-scada.conf` with a distinct `nodeName` (`node1`, `node2`, `node3`). Use those identities in processor and driver node lists and retain the replica-set operation timeout for change stream recovery.
- In that deployment only the dedicated Patroni services start PostgreSQL. Use `pg-primary:5432` for HMI and SQL loader connections, run one loader per host-local spool, and retain the client TCP timeout settings for database and proxy failover.
- Keep docs in sync with code changes
- Architecture diagrams should be updated when protocol drivers or major services change
- Screenshots go in `screenshots/` subdirectory
- Use relative links to reference other docs and source files
- Renaming a heading changes its anchor: search for links to it (`grep -rn '#old-anchor'`) and update them; for README/index links `node docs/sync-index.mjs --check` catches it

## Verification

- `node docs/sync-index.mjs --check` — root `index.md` matches `README.md`; their links and heading anchors resolve
- `node docs/check-links.mjs` — every relative link/anchor in tracked Markdown resolves to a committed file (exit 1 otherwise)
