# PostgreSQL connection settings

The JSON-SCADA programs that use the PostgreSQL/TimescaleDB historian share one
setting, `postgresqlConnectionString` in `conf/json-scada.json`:

```json
{
  "nodeName": "mainNode",
  "mongoConnectionString": "mongodb://127.0.0.1:27017/json_scada?replicaSet=rs1",
  "mongoDatabaseName": "json_scada",
  "postgresqlConnectionString": "postgresql://json_scada@127.0.0.1:5432/json_scada"
}
```

Restart the programs after changing it. Without the field they connect as the
value above shows.

## Precedence

1. A program's own full connection string, which replaces everything below (see the table).
2. The libpq environment variables `PGHOST` (or `PGHOSTADDR`), `PGPORT`, `PGDATABASE`, `PGUSER`, `PGPASSWORD` and `PGSSLMODE`. Each one replaces only its own part of the URI.
3. `postgresqlConnectionString`.
4. Defaults: `127.0.0.1:5432`, database and user `json_scada`.

A variable set for one service therefore overrides the file for that service.
Check the service's environment when a change to the file has no effect.

## The URI

`postgresql://user:password@host:port/database?sslmode=verify-full&sslrootcert=/path/ca.crt&sslcert=/path/client.crt&sslkey=/path/client.key`

* Percent-encode special characters of the user and password (`@` is `%40`, `:` is `%3A`, a space is `%20`).
* Only URIs are accepted, not `host=... user=...` strings.

## Password

Prefer a URI without a password and a password file: `~/.pgpass` of the service
user, `%APPDATA%\postgresql\pgpass.conf` on Windows, or `PGPASSFILE`. The order
is `PGPASSWORD`, the URI, then the password file. A password written in
`json-scada.json` requires restricting read access to that file.

When none of them has a password, the web server, the OPC UA server historian
and the MCP server send `json_scada`, the password of a standard installation.

## Programs

| Program | Own connection string |
|---|---|
| [Web server](../src/server_realtime_auth/README.md) | none |
| [SQL loader](../src/process_pg_sql/README.md) | `JS_PGSQL_CONNECTION_STRING` |
| [UNS publisher](../src/uns-publisher/README.md) | `JS_MQTTUNS_PG_CONNECTION_STRING` |
| [OPC UA server historian](../src/OPC-UA-Server/README.md) | `postgresConnectionString` of its protocol connection |
| [Alarm analytics](../src/alarm-analytics/README.md) | none |
| [MCP server](../src/mcp-json-scada-db/README.md) | `JS_MCPJSDB_POSTGRES_URL` |

## What does not read the file

Set these separately when the database moves:

* [Grafana](#grafana) and [Metabase](#metabase), as described below.
* `psql`, the schema scripts, the installers and the shell SQL loaders of the Docker Compose demo: `PG*` variables or command options.
* DBX Web of the all-in-one Docker image, which has a local profile.

## Grafana and Metabase

Each has two PostgreSQL connections, set in different places:

| | Application database (its own settings) | Historian (`json_scada`) |
|---|---|---|
| Grafana | `grafanaappdb`: `GF_DATABASE_*` or `grafana.ini` | data source `PostgreSQL-JSON_SCADA` |
| Metabase | `metabaseappdb`: `MB_DB_*` | database connection `jsonscada_pg` |

None of these read the `PG*` variables or `json-scada.json`. On a new server,
first create or restore `grafanaappdb` and `metabaseappdb`
(`sql/grafanaappdb.sql`, `sql/metabaseappdb.sql`, or a dump of the old ones) and
allow the Grafana and Metabase hosts in `pg_hba.conf`. The historian data source
and connection are stored inside those application databases.

### Grafana

Application database:

| Variable | Key of `[database]` in `grafana.ini` | Standard installation |
|---|---|---|
| `GF_DATABASE_TYPE` | `type` | `postgres` |
| `GF_DATABASE_HOST` (`host:port`) | `host` | `127.0.0.1:5432` |
| `GF_DATABASE_NAME` | `name` | `grafanaappdb` |
| `GF_DATABASE_USER` | `user` | `postgres` |
| `GF_DATABASE_PASSWORD` | `password` | empty |
| `GF_DATABASE_SSL_MODE` | `ssl_mode` | `disable`; else `require` or `verify-full` |
| `GF_DATABASE_CA_CERT_PATH` | `ca_cert_path` | unset |
| `GF_DATABASE_CLIENT_CERT_PATH`, `GF_DATABASE_CLIENT_KEY_PATH` | `client_cert_path`, `client_key_path` | unset |

A `GF_*` variable wins over `grafana.ini`.

Historian data source: change it in **Connections > Data sources >
PostgreSQL-JSON_SCADA** (host, database `json_scada`, user `grafana`, password,
TLS mode). It has no variables of its own. To set it from the environment, add a
provisioning file, which overrides the stored record at each Grafana start:

```yaml
apiVersion: 1
datasources:
  - name: PostgreSQL-JSON_SCADA
    uid: f4dfcd5e-956e-4186-b0ed-abc6496b08b0
    type: grafana-postgresql-datasource
    access: proxy
    url: $JS_GRAFANA_PG_HOST
    user: $JS_GRAFANA_PG_USER
    isDefault: true
    jsonData:
      database: json_scada
      sslmode: disable
      timescaledb: true
    secureJsonData:
      password: $JS_GRAFANA_PG_PASSWORD
```

Set the three variables in the Grafana service, for example
`JS_GRAFANA_PG_HOST=dbhost:5432` and `JS_GRAFANA_PG_USER=grafana`. Keep the
`uid`: the dashboards refer to it. The names `JS_GRAFANA_PG_*` are only those
used by this example.

### Metabase

Application database:

| Variable | Standard installation |
|---|---|
| `MB_DB_TYPE` | `postgres` |
| `MB_DB_HOST` | `localhost` |
| `MB_DB_PORT` | `5432` |
| `MB_DB_DBNAME` | `metabaseappdb` |
| `MB_DB_USER` | `postgres` |
| `MB_DB_PASS` | empty |
| `MB_DB_CONNECTION_URI` | unset. A JDBC URI replacing the variables above, for TLS options: `jdbc:postgresql://dbhost:5432/metabaseappdb?user=postgres&password=secret&sslmode=verify-full` |

Historian connection: change it in **Admin settings > Databases >
jsonscada_pg** (host, port, database `json_scada`, user, password, SSL). No
environment variable sets it.

### Where to set the variables

| Installation | Grafana | Metabase | Apply with |
|---|---|---|---|
| Windows | `<env>` elements of `platform-windows\services\JSON_SCADA_grafana.xml` | the same in `JSON_SCADA_metabase.xml` | restart the service |
| Ubuntu | `/etc/grafana/grafana.ini` | `environment=` in `/etc/supervisor/conf.d/metabase.ini` | `systemctl restart grafana-server`; `supervisorctl update` |
| RHEL and compatibles | `/etc/grafana/grafana.ini` | `environment=` in `/etc/supervisord.d/metabase.ini` | `systemctl restart grafana-server`; `supervisorctl update` |
| All-in-one Docker image | `docker run --env GF_DATABASE_HOST=dbhost:5432` | `docker run --env MB_DB_HOST=dbhost` | recreate the container |
| Docker Compose demo | `environment:` of `grafana` and `conf/grafana-provisioning` | `environment:` of `metabase` | `docker compose up -d` |

* In a supervisor `environment=` line, quote values and write `%` as `%%`.
* Running the Linux installer again replaces `metabase.ini` with the new version (the old file is backed up): apply the change again. A changed `grafana.ini` is kept.
* The all-in-one image defines the standard values of the tables above as image variables, so `--env` replaces them. It still creates its own local databases, which are then unused.
* Grafana provisioning files go in `/etc/grafana/provisioning/datasources`, or `platform-windows\grafana-runtime\conf\provisioning\datasources` on Windows.

## Docker

* **All-in-one image:** its `conf/json-scada.json` connects as the `postgres` superuser to the local database, and the image sets no `PG*` variables. A configuration volume kept from an older image gets the field at startup. For `psql` inside the container use `psql -h 127.0.0.1 -U postgres json_scada`.
* **Docker Compose demo:** `demo-docker/conf/json-scada.json` points to the `jsdemo_timescaledb` service. The shell SQL loaders, Grafana and Metabase keep their variables in the compose file.
* **Swarm:** the [deployment commands](docker_image.md#three-node-redundant-docker-swarm) pass `PG*` variables and a password file, which override the file.

## For developers

The rule is implemented in `pg-config.js`, identical in `server_realtime_auth`,
`process_pg_sql`, `uns-publisher/lib` and `OPC-UA-Server`, with a TypeScript copy
in `mcp-json-scada-db/src/jsonscada`, and in
`alarm-analytics/internal/store/connstring.go`. Change them together.
