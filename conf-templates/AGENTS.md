# DOX: conf-templates — Configuration Templates

## Purpose

Template configuration files for all JSON-SCADA services: Nginx web server, MongoDB, PostgreSQL, Node.js apps, protocol drivers, Grafana, Metabase, Supervisor, and TLS certificates. These are the reference/default configs used during installation.

## Ownership

- conf-templates owns all configuration file templates
- Platform-specific installers reference these templates during setup

## Local Contracts

- All files here are templates — actual deployed configs may vary per platform
- Naming convention matches the service/component they configure
- `nginx_http.conf` / `nginx_https.conf` — web server config (choose one)
- Proxy locations of server_realtime_auth (`/`, `/Invoke/display`, `/nodered/`, `/log-io/`) forward `Host $http_host`, with the port: its websocket upgrades compare the browser `Origin` to it
- HTTPS proxy locations send `X-Forwarded-Proto $scheme` next to `X-Real-IP` (server_realtime_auth marks its session cookies `Secure` from it); keep the platform `json_scada_https.conf` copies in step
- `json-scada.json` — central application config
- `supervisord.conf` — process manager config
- `swarm-postgres.yml` — separate historian stack for the three-node Docker Swarm. Keep each Patroni and etcd member pinned to its host and persistent volume. The HMI and loaders use the HAProxy service alias `pg-primary` on `scada-net`.
- `swarm-patroni.yml` and `swarm-postgres-haproxy.cfg` — synchronous TimescaleDB replication and primary-only SQL routing. Mount site credentials as Swarm secrets. Deployment and failover checks are in the [Swarm guide](../docs/docker_image.md#three-node-redundant-docker-swarm).
- `screen_list.js` — SVG screen definitions
- `scada_lib_*.svg` — copy the nine animated symbol sheets from `svg/` without changes.
- `scada_anim_*.svg` — copy the six Animation Lab displays from `svg/` without changes.
- `config_viewers.js` — viewer configuration
- `customized_module.js` — custom module configuration
- `iccp_config.txt` — ICCP driver configuration
- `log.io-file.json` — Windows log viewer inputs (copied to `conf\` on install only). Each `/json-scada/log/<logname>.out.log` path must be the `<logname>` of a `platform-windows/service-templates` service; `opcdaserver.log` is written by the OPC DA server itself
- Grafana dashboards in `grafana-dashboards/` subdirectory
- `json-scada-config.xlsm` / `.ods` — Excel/LibreOffice config workbooks
- TLS/cert files: `nginx.crt`, `nginx.key`, `openssl.cnf`

## Work Guidance

- When modifying templates, ensure backwards compatibility with existing installs
- Document new configuration parameters with comments
- Keep Excel/ODS config workbooks in sync with actual config file structure

## Verification

- Validate JSON/XML/INI syntax after changes
- Compare against corresponding service documentation
- Render the historian manifest with `docker stack config -c conf-templates/swarm-postgres.yml` from the repository root.
