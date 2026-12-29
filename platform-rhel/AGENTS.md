# DOX: platform-rhel — RHEL 9/10, Rocky, Alma Deployment

## Purpose

Automated installation and configuration scripts for deploying JSON-SCADA on RHEL 9 and RHEL 10 and compatible derivatives (Rocky Linux, AlmaLinux 9/10). One installer and one config set serve both versions on x86-64 and ARM64.

## Ownership

- platform-rhel owns the RHEL installer, the Inkscape+SAGE build script and the service configs for RHEL 9 and 10
- Former `platform-rhel9/` and `platform-rhel10/` were merged here; never split it again into per-version or per-architecture copies

## Local Contracts

- **Installer:** one `json-scada-install.sh`. `JS_EL` = `rpm -E %rhel` (9 or 10, anything else exits) and `JS_ARCH` (`amd64`/`arm64`, from `uname -m`) gate the differences:
  - RHEL 9: Python `python3.12` + `python3-tkinter`, Docker CE (x86-64), RPM Fusion ffmpeg, `mongod` SELinux module
  - RHEL 10: Python `python3`, Podman only, no ffmpeg, no `mongod_t` SELinux type (`mongod` is unconfined), no `dnf module disable` (RHEL 10 has no AppStream modules)
  - TimescaleDB: Timescale's full build `timescaledb-2-postgresql-18` with Toolkit and `timescaledb-tune` on x86-64, the Apache licensed PGDG `timescaledb_18` on ARM64 (Timescale has no ARM64 packages; no retention policies there). `js_ts_replace_apache` replaces the PGDG build on x86-64 upgrades, `js_ts_restore_files` must follow it (the replacement deletes the files that Timescale's scriptlets copied, unseen by `rpm -V`), and `js_pg_retention` sets the `hist` retention. ARM64 adds the pgdg `.rpmnew` fix and the TimescaleDB packagecloud repo
  - `postgresql.conf` is tuned only when `js_install_config` installed the shipped file, then recorded with `js_record`
  - CIM-EMS demo seed (`demo_cim_*.json`) on x86-64 only
- `inkscape-plus-sage.sh` branches on `JS_EL` for its build dependencies
- **Build prerequisites:** install development groups separately from Maven and the Java 21 JDK; if either installation fails, restore previously running programs on upgrades and stop. The build and PLC4J service use Java 21 explicitly
- **Upgrades:** re-running the installer over an existing installation upgrades it through `../platform-linux/install-lib.sh` (see [platform-linux/AGENTS.md](../platform-linux/AGENTS.md)): config files via `js_install_config`/`js_install_inis`, database init and demo import only without existing data, programs restored at the end. Installations made from `platform-rhel9/` or `platform-rhel10/` upgrade by running this installer; `js_unmodified` also checks the git history of those former paths
- **Java:** Maven pulls in Java 17, which plain `java` may resolve to. Programs that need Java 21 (`metabase.ini`, the PLC4J build and service) name it explicitly
- **SELinux:** `json-scada-mongod.cil` is the policy module the installer loads for `mongod`; add rules there, not with `audit2allow` at install time
- **Autostart:** programs that exit without configuration in the demo database (`iccp_client.ini`) ship with `autostart=false`
- Installer scripts are committed executable, so the installer's `chmod +x` leaves the checkout unchanged
- **Process manager:** Supervisor (`supervisord.conf`); `.ini` commands that call scripts in this folder use `/home/jsonscada/json-scada/platform-rhel/`, replaced at installation by the real user and folder (see `js_render` in [platform-linux/AGENTS.md](../platform-linux/AGENTS.md))
- **CIM-EMS driver:** `cim_ems.ini` and the Svedala demo field simulator `cim_ems_demo_field.ini` (both `autostart=false`); the venv is created by `platform-linux/build.sh` (x86-64 only)
- One `.ini` file per service (same structure as Ubuntu platform). Name each log `log/<program>.log` after its `[program:]`, the name the AdminUI process manager and MCP diagnostics use; only `cs_data_processor-go` shares `cs_data_processor.log`
- IEC 61850: only `iec61850client.ini`/`iec61850server.ini`, which run the Go drivers `bin/iec61850_client`/`bin/iec61850_server` built by `platform-linux/build.sh`; no separate Go-variant programs
- **Telegraf:** only the package is installed (and upgraded, for 1.40.0 or later); `telegraf_manager.ini` (`autostart=true`) runs it, as on Ubuntu
- **IEC61131:** Supervisor starts `iec61131runtime` by default. After building on a fresh database, the installer deploys the `level_control` demo project before starting Supervisor.
- **No `grafana_server.ini`, `json_scada_http_open.conf`** — fewer config variants than Ubuntu
- `grafana.ini` is Grafana's own config: the installer skips it in `js_install_inis`; Grafana runs as a systemd service
- Nginx configs: `nginx.conf`, `json_scada_http.conf`, `json_scada_https.conf`, `fastcgi.conf`; the `allow` list must hold both `127.0.0.1` and `::1`, or `http://localhost` returns 403
- Database configs: `mongod.conf`, `postgresql.conf` (needs `glibc-langpack-en` for `en_US.UTF-8`), `pg_hba.conf`

## Work Guidance

- Forward WebSocket upgrades on `/Invoke/display` over HTTP/1.1 with `Host $http_host` in every Nginx site variant, including the commented HTTPS example.

- The installer handles: package installation (dnf), MongoDB replica set, PostgreSQL, Node.js, Supervisor configs
- Keep RHEL version and CPU differences inside `JS_EL`/`JS_ARCH` conditionals; prefer one shared command when a package works on both
- SELinux context may need adjustments for Nginx and custom services

## Verification

- `bash -n json-scada-install.sh inkscape-plus-sage.sh`
- Run the installer on fresh RHEL / Rocky / Alma 9 and 10 machines (a systemd-enabled `rockylinux/rockylinux:9`/`:10` container works for x86-64)
- Validate all daemons via `supervisorctl status` and the services `mongod`, `postgresql-18`, `nginx`, `grafana-server`
