# SQL Folder

Here the _cs_data_processor_ process writes SQL files to be passed to the PostgreSQL database: `pg_hist_*.sql` (historian, `hist` table) and `pg_rtdata_*.sql` (latest values, `realtime_data` table).

The _process_pg_hist_ and _process_pg_rtdata_ services must be running to load the SQL files into the database and delete them. Both run the Node.js loader in [src/process_pg_sql](../src/process_pg_sql/README.md), one per queue.

In case of lost connection to the database server, SQL files will accumulate here for later upload.

The database server is `postgresqlConnectionString` of `conf/json-scada.json`; `PG*` environment variables override it, and the password can be kept in a _.pgpass_ file. See [PostgreSQL connection settings](../docs/postgresql_connection.md). `psql` does not read `json-scada.json`.

This folder also holds the database creation and maintenance scripts (`create_tables.sql`, `delete_old.*`, `grafanaappdb.sql`, `metabaseappdb.sql`).
