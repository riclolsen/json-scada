# DOX: platform-linux — Generic Linux Build & Management Scripts

## Purpose

Cross-distribution Linux scripts for building, exporting, and managing JSON-SCADA processes. These scripts work across Ubuntu, RHEL, and other Linux distributions.

## Ownership

- platform-linux owns generic Linux management scripts
- Distribution-specific installers (platform-ubuntu, platform-rhel) own their automation

## Local Contracts

- `build.sh` — build all Go/Node.js/.NET components for Linux, including the custom-developments templates and the KOR1 and level control 3D apps, which require Node.js 22.23.4 or newer; also runs `src/cim-ems/install.sh` (Python venv for the CIM-EMS driver, skipped on non-x86_64) and installs the `mcp-grafana` release binary into `bin/` after checking its SHA-256 against the release checksums (a failure only warns; keep `MCP_GRAFANA_VERSION` in step with both Dockerfiles and the Windows build scripts)
- `restart_processes.sh` — restart all JSON-SCADA processes
- `restart_protocols.sh` — restart protocol driver processes only
- `export_project.sh` — export project configuration (argument: zip file name, `.zip` included; written to `tmp/`, zipped with `zip` or else `python3 -m zipfile`)
- `import_project.sh` — import project configuration; changes nothing unless all six collection files are in `tmp/` (empty files allowed), exits non-zero when a `mongoimport` or copy fails. Running processes recreate their own `processInstances` and system `realtimeData` records as soon as the collections are emptied, so those two are deleted by their unique keys (`mongoimport --mode=delete --upsertFields`) and upserted, retried up to 30 times. The tags are imported in small files, the `_System.` tags first: one long file loses the race against the running processes again and again, and the import then outlasts the proxy timeout. SVGs and `screen_list.js` are optional. Keep the six flat collection files compatible with legacy ZIPs. The realtime server adds and restores the versioned project section
- Both project scripts are run by `server_realtime_auth` from `<install root>/platform-linux` and take the install root from `JS_INSTALL_DIR`, else the parent of their own folder (never `~`, the Docker image installs in `/app/json-scada`); they read `conf/json-scada.json` (or `JS_CONFIG_FILE`) with `node`, not `jq`
- Both Dockerfiles copy `export_project.sh`, `import_project.sh`, `restart_processes.sh` and `restart_protocols.sh` to `/app/json-scada/platform-linux/`: keep that list in step when these scripts are added, renamed or removed. They run as the `jsonscada` service user, which owns `/app/json-scada/tmp` (created in the Dockerfiles; the install root itself is root-owned)
- `install-lib.sh` — POSIX sh helpers sourced by every distribution installer (`. ../platform-linux/install-lib.sh; js_begin`) so that re-running an installer over an existing installation is a clean upgrade. Upgrade = `git pull` + the same installer again:
  - Sourcing it runs `js_resolve_target`: sets the service user `JS_USERNAME`, `JS_HOME` and the install root `JS_ROOT`. New installations use the checkout and its owner (or `JS_USERNAME` from the environment); existing ones keep the user and folder in the installed `server_realtime_auth.ini`, and any other choice stops the installer, as does root. Never hardcode a user, `~/json-scada` or `/home/jsonscada` in installers, `build.sh` or helper scripts
  - `js_render` replaces `/home/jsonscada/json-scada` and `user=jsonscada` in every installed config file. Shipped files keep those literals (the Docker images copy them unrendered); compare installed files only with rendered versions. Other uses of `jsonscada` (default passwords, upstream names) are not rendered
  - `js_begin` detects an existing installation (`/var/lib/json-scada/installed-commit`, the `server_realtime_auth.ini` program, `bin/calculations` or MongoDB `WiredTiger` data), refuses a checkout that does not contain the installed commit unless confirmed, backs up `conf/` and the Supervisor program dir to `backup/upgrade_<date>_<time>/`, records running programs in `/var/lib/json-scada/running-programs`, stops all Supervisor programs and raises the MongoDB FCV (`mongo-fcv.js`) before packages are upgraded
  - `js_install_config SRC DEST` installs every system config file: on upgrades a locally changed DEST is kept and the new file goes to `DEST.jsnew` (return 2). "Unchanged" = checksum in `/var/lib/json-scada/config-manifest` or equal to any git version of SRC (for `platform-rhel/` and `platform-ubuntu/` also of the former per-version folders `platform-rhel9/`, `platform-rhel10/`, `platform-ubuntu-2404/`, `platform-ubuntu-2604/`). `js_record` updates the manifest after a scripted edit of an installed file
  - `js_install_inis SRCDIR DESTDIR [SKIP]` installs Supervisor programs: a changed program file gets the new version with its `autostart` kept per section (warning if other lines were changed too); unchanged program files no longer shipped are removed. `SKIP` names `.ini` files that must not be in DESTDIR: they are not installed, existing copies are removed (backed up on upgrades) and their programs are not restarted
  - The installers run with `sudo` (documented) or as a normal user: test, compare and read system files (`/etc`, `/var/lib/pgsql`, `$JS_STATE_DIR`) with `sudo`, or a file that cannot be read is taken as missing and overwritten
  - `js_pg_prepare MAJOR` sets `JS_PG_HAS_DATA` and `JS_PG_KEEP_MAJOR` (data in an older major cluster: do not initdb, configure or start MAJOR; the old cluster keeps serving). `js_pg_upgrade` runs `ALTER EXTENSION ... UPDATE` for timescaledb/timescaledb_toolkit and `sql/analytics.sql`
  - `js_pg_retention` keeps 45 days of `hist` where `create_tables.sql` could not add the TimescaleDB policy (Apache licensed build): `json-scada-hist-retention.timer` runs `drop_chunks` daily, replaced by the policy when `js_ts_replace_apache` installs the full build. An upgrade must never delete existing history: with data older than 45 days it only reports the command
  - `js_mongo_has_data` (json_scada database exists) chooses between the demo seed and `js_mongo_upgrade` (FCV + `mongo_seed/b_create-db.js` via mongosh stdin)
  - `js_append_once` for lines added to system or user files; `js_finish` restarts the recorded programs on upgrades (`supervisorctl reload` first), stores the installed commit and prints the warnings (also in `log/upgrade.log`)
- `mongo-fcv.js` — raises the MongoDB feature compatibility version to the server version (standalone or single-member replica set only)

## Work Guidance

- Scripts should be POSIX-compatible (bash + standard tools)
- Assume `supervisorctl` for process management
- Detect distribution at runtime for package-appropriate behavior
- Installer rules for clean upgrades (all `platform-ubuntu`/`platform-rhel` installers): copy system config files only with `js_install_config`/`js_install_inis`, never plain `cp`; database initialization and demo imports only in the "no data" branch; appends through `js_append_once`; services started with `systemctl restart` (package upgrades leave the old daemon running); `mkdir -p`; `gpg --dearmor --yes`; keep the user's files in `conf/` (copy templates only when missing)
- `js_retire_telegraf_listener` removes what earlier versions installed for the removed UDP listener, keeps locally changed Telegraf files and stops the `telegraf` service only when nothing but the package configuration is left. `js_mongo_upgrade` reports the `RETIRED` lines of `b_create-db.js`

## Verification

- Run `build.sh` on both Ubuntu and RHEL to verify cross-distro compatibility
- Test `restart_processes.sh` and `restart_protocols.sh` with a running deployment
- Installers: `dash -n` on each `json-scada-install*.sh` and on `install-lib.sh`; upgrade test = install the previous release, change configs and `autostart`, `git pull`, run the installer again, check `log/upgrade.log`, the `.jsnew` files and that data and running programs are back
