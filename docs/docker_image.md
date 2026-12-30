# Docker Image

This is an all-in-one docker image for JSON-SCADA based on Ubuntu 24.04.

This is a full executable docker demo for the system. It can be reconfigured and customized for your needs.

For a redundant installation across three hosts, go to [Three-node redundant Docker Swarm](#three-node-redundant-docker-swarm).

It includes

- MongoDB Community as the core database server.
- PostgreSQL/TimescaleDB for time series historian.
- Grafana for dashboards with the PostgreSQL data source. PostgreSQL is the only plugin shipped in the bundled plugin directories. Automatic plugin preinstallation is disabled. Existing Grafana volumes keep their plugins.
- IEC 60870-5-104 Client that connects to the online demo for data acquisition.
- IEC 60870-5-104 Server listening on the localhost.
- DNP3 Server.
- Modbus client and server (Go).
- BACnet/IP client (Go). Broadcast discovery does not cross a Docker bridge network: use device addresses or a BBMD.
- Siemens S7 client (Go).
- Beckhoff ADS client (Go), experimental.
- MQTT client (Go).
- Sparkplug B driver (Go): primary host application, application or edge node.
- OPC UA Server.
- OPC UA Client.
- MQTT Sparkplug B.
- Metabase.
- [DBX Web](https://github.com/t8y2/dbx) under **Engineering → DBX** for administrators. The all-in-one container shares one workspace among admins. Its local MongoDB and PostgreSQL profiles open `json_scada` with write access. DBX listens on loopback and uses the JSON-SCADA session through `/dbx/`. Keep port 4224 private.
- IEC 61131-3 soft-PLC with the tank level control demo (connection `LEVELDEMO`, project `level_control` listed in the Admin UI PLC Programs page, display `plc_level_control`).
- And more.

## Run Instructions

Be sure to have the ports free. The ports are: 80, 9000, 4840, 2404, 20000 and 6001. Use sudo if needed.

    sudo docker pull ricardolo/json-scada:latest
    sudo docker run -p 80:80 -p 9000:9000 -p 4840:4840 -p 2404:2404 -p 20000:20000 -p 6001:6001 -d --name=json_scada ricardolo/json-scada:latest
    # open http://127.0.0.1:80 on a browser

The image declares no volumes, so everything lives in the container's writable layer and is lost when the container is removed (stopping and restarting it keeps the data). To keep the data across container re-creation or image upgrades, mount named volumes on the stateful folders:

    sudo docker run -p 80:80 -p 9000:9000 -d --name=json_scada \
      -v scada-mongodb:/var/lib/mongodb -v scada-postgresql:/var/lib/postgresql -v scada-grafana:/var/lib/grafana \
      -v scada-dbx:/var/lib/dbx \
      -v scada-svg:/app/json-scada/svg -v scada-conf:/app/json-scada/conf -v scada-etc:/etc \
      ricardolo/json-scada:latest

A named volume that is empty on first use is filled from the image content of its folder. Keep the same volume set when upgrading; the files in `/etc`, `conf` and `svg` then come from the volumes, not the new image.

DBX seeds both profiles only on first use. Keep the entire `/var/lib/dbx` volume, including its hidden key, to preserve profile changes and saved credentials.

The MCP server for AI assistants listens at http://127.0.0.1:6001/mcp once its `mcp_server` program is started from Supervisor.

Or with Podman

    podman pull docker.io/ricardolo/json-scada:latest
    # redirect port 80 to an upper port as podman doesn't have root access by default
    podman run -p 8090:80 -p 9000:9000 -p 4840:4840 -p 2404:2404 -p 20000:20000 -p 6001:6001 -d --name=json_scada docker.io/ricardolo/json-scada:latest
    # open http://127.0.0.1:8090 on a browser

## Access Instructions

On the first start of each container, the default entrypoint extracts the packaged services locally and verifies the Metabase JAR before starting Supervisor. No additional downloads are required. Allow several minutes for startup and budget about 4 GB of writable container space for extraction on amd64, in addition to database and log storage. Restarting the same container reuses the files. Recreating it repeats extraction.

Keep the default entrypoint for the all-in-one image. The non-root Swarm commands below are available directly and skip extraction. Other programs that need packaged files must run after preparation, for example with `docker exec` in the running container.

Wait for database seeding and protocol communication to begin.

Open http://127.0.0.1 on a browser (like Chrome, Safari or Firefox).

Login credentials are user="admin" and password="jsonscada".

To manage processes, access the Supervisor web interface at http://127.0.0.1:9000 (same credentials as above).

# Image build instructions

Clone the whole repository on the host computer.

    git clone --recurse-submodules https://github.com/riclolsen/json-scada --config core.autocrlf=input
    
Go to the json-scada folder to create the image.

    cd json-scada
    sudo docker build --pull --no-cache -t json-scada:latest -f Dockerfile .

The build compresses groups of runtime files in parallel. Use `--build-arg PACK_JOBS=2` to reduce the number of concurrent archive jobs from four on a memory-constrained builder.

The build compiles the drivers in a separate builder stage, so the image carries the runtimes (Node.js, Java, Python) but no compilers or Go toolchain. To change a driver, rebuild the image or use [compile-docker](../compile-docker/README.md).

To use [Percona Server for MongoDB](https://docs.percona.com/percona-server-for-mongodb/9.0/) 9.0 instead of MongoDB, build `Dockerfile.percona`. It is the same image except that the server, `mongos`, `mongosh` and the database tools (`mongodump`, `mongorestore`, ...) all come from Percona's repository, with Percona's install-time telemetry turned off. It runs `mongod` with the same command line and data directory as the standard image.

    sudo docker build --pull --no-cache -t json-scada:percona -f Dockerfile.percona .

## Three-node redundant Docker Swarm

Use this procedure for a fresh cluster. All three Linux hosts run the same published JSON-SCADA image. Each host keeps a full MongoDB copy and can serve the HMI and run the active data processor. With one host offline, the two survivors retain both Swarm manager quorum and MongoDB write quorum. Allow time for a MongoDB election, client reconnection and SCADA heartbeat takeover. [JSON-SCADA image on Docker Hub](https://hub.docker.com/r/ricardolo/json-scada) · [Docker manager quorum](https://docs.docker.com/engine/swarm/admin_guide/)

| Linux hostname | SCADA `nodeName` | Example private IP | MongoDB service on the overlay | Application services |
| --- | --- | --- | --- | --- |
| `scada1` | `node1` | `10.20.0.11` | `mongo1:27017` | `web1`, `processor1` |
| `scada2` | `node2` | `10.20.0.12` | `mongo2:27017` | `web2`, `processor2` |
| `scada3` | `node3` | `10.20.0.13` | `mongo3:27017` | `web3`, `processor3` |

The standard image command launches Supervisor, a local MongoDB, PostgreSQL and a demo initializer. The Swarm services below select their executables explicitly. MongoDB holds the shared tags, configuration, users, alarms and events. The explicit commands keep the bundled PostgreSQL server and its demo initializer disabled in every JSON-SCADA container. The separate Patroni stack owns PostgreSQL/TimescaleDB. Grafana and Metabase can be deployed separately if used. Swarm manages the processes in this installation.

### 1. Form the Swarm and select the image

Use three independent hosts with stable private addresses, synchronized clocks, Docker Engine, and local disk space for a full database on **each** host. Swarm placement uses the Linux hostname. The processor and driver use the SCADA `nodeName` column for redundancy. Between the three hosts permit TCP 2377, TCP/UDP 7946, UDP 4789 and IP protocol 50 (ESP) for the encrypted overlay. Restrict these to the cluster network. Allow TCP 8080 only from the trusted HMI proxy or commissioning workstation. MongoDB needs no published host port. [Docker overlay networking](https://docs.docker.com/engine/network/drivers/overlay/)

On `scada1`, initialize the Swarm and obtain the manager join command.

```bash
docker swarm init --advertise-addr 10.20.0.11
docker swarm join-token manager
```

Run the printed **manager** join command once on each of `scada2` and `scada3`, adding `--advertise-addr` with that host's private IP if it has multiple interfaces. On `scada1`, verify that all three are Ready and Active, with one Leader and two Reachable managers. Run the remaining Bash deployment blocks in the same shell on `scada1` unless indicated.

```bash
docker node ls
docker network create --driver overlay --opt encrypted scada-net
docker pull ricardolo/json-scada:latest
SCADA_IMAGE=$(docker image inspect ricardolo/json-scada:latest --format '{{index .RepoDigests 0}}')
printf 'Deploying %s\n' "$SCADA_IMAGE"
MONGO_UID=$(docker run --rm "$SCADA_IMAGE" id -u mongodb)
SCADA_UID=$(docker run --rm "$SCADA_IMAGE" id -u jsonscada)
```

Record the resolved digest with your deployment settings. Use hosts with the same architecture and image account IDs for the commands below. Using the digest keeps a later pull of `latest` from changing the database binary during node recovery.

### 2. Start one persistent MongoDB member on each host

Create the secrets once. The member key authenticates MongoDB servers to each other. The JWT key lets any HMI replica validate the same login. Keep recoverable copies in your site's secret store. The commands below use a private bootstrap directory on the manager.

```bash
(
  set -eu
  umask 077
  mkdir -m 700 scada-bootstrap
  openssl rand -base64 756 > scada-bootstrap/member.key
  openssl rand -hex 48 > scada-bootstrap/jwt.key
  docker secret create scada-member-key scada-bootstrap/member.key
  docker secret create scada-jwt scada-bootstrap/jwt.key
)

for i in 1 2 3; do
  docker service create --detach --name "mongo$i" --hostname "mongo$i" \
    --constraint "node.hostname==scada$i" --network scada-net --endpoint-mode dnsrr \
    --mount "type=volume,source=scada-mongo$i,target=/var/lib/mongodb" \
    --user mongodb --env HOME=/tmp --env GLIBC_TUNABLES=glibc.pthread.rseq=0 \
    --secret "source=scada-member-key,target=member.key,uid=$MONGO_UID,mode=0400" \
    --stop-grace-period 90s \
    --health-cmd "mongosh --quiet --host 127.0.0.1 --eval 'quit(db.runCommand({ping:1}).ok ? 0 : 1)'" \
    --health-interval 30s --health-timeout 10s --health-start-period 60s \
    "$SCADA_IMAGE" /usr/bin/mongod --replSet rs1 --bind_ip_all \
    --dbpath /var/lib/mongodb --keyFile /run/secrets/member.key --wiredTigerCacheSizeGB 1 \
    --setParameter journalCommitInterval=10 --setParameter minSnapshotHistoryWindowInSeconds=10 \
    --setParameter storageEngineConcurrencyAdjustmentAlgorithm=fixedConcurrentTransactions
done
docker service ls
```

Wait for `1/1` on each service. Use `docker service ps --no-trunc mongo1` and `docker service logs mongo1` to diagnose startup. Each service name resolves directly to one member on the overlay. Each named volume belongs to its host. The placement constraint keeps a failed member from restarting against an empty disk on another host. Size the example 1 GiB WiredTiger cache for your workload. The `--setParameter` options match the `mongod.conf` of the Linux and Windows installers: frequent journal flushes (change streams only deliver journaled writes), a short snapshot history and fixed concurrency tickets. [Docker service placement and volumes](https://docs.docker.com/engine/swarm/services/)

### 3. Initialize the replica set and seed JSON-SCADA once

On `scada1`, connect to the **local** MongoDB task. The localhost exception permits creation of the first administrator. Begin on an empty volume. For an existing deployment, use its authenticated restore or migration procedure. [MongoDB keyfile bootstrap](https://www.mongodb.com/docs/manual/tutorial/deploy-replica-set-with-keyfile-access-control/)

```bash
MONGO_CID=$(docker ps -q --filter label=com.docker.swarm.service.name=mongo1)
docker exec -it "$MONGO_CID" mongosh 'mongodb://127.0.0.1:27017/admin?directConnection=true'
```

At the `mongosh` prompt, initiate `rs1` once. The member names below are also the addresses that MongoDB advertises to clients. Repeat `db.hello().primary` until it reports the elected member.

```javascript
rs.initiate({
  _id: "rs1",
  members: [
    { _id: 0, host: "mongo1:27017" },
    { _id: 1, host: "mongo2:27017" },
    { _id: 2, host: "mongo3:27017" }
  ]
})
db.hello().primary
```

Create the first user **locally on the elected primary**. If a different host won the election, exit the shell, repeat the preceding `docker ps` and `docker exec` on that host with its service name, and connect to its loopback address. Confirm `db.hello().isWritablePrimary` returns `true`. Choose a strong administrator password. For the separate `scadaApp` account, generate and save a random 64-character hexadecimal password in your password manager. This format can be inserted into a URI without percent-encoding.

```javascript
db.createUser({ user: "clusterAdmin", pwd: passwordPrompt(), roles: ["root"] })
db.auth("clusterAdmin", passwordPrompt())
const scada = db.getSiblingDB("json_scada")
scada.createUser({ user: "scadaApp", pwd: passwordPrompt(), roles: ["readWrite", "dbAdmin"] })
rs.status().members.map(m => [m.name, m.stateStr])
```

Wait for one `PRIMARY` and two `SECONDARY` members. Exit `mongosh`. Back in Bash on `scada1`, connect through the replica-set URI for schema creation and import. These commands route writes to the current primary and prompt for the **MongoDB administrator** password. Import only the three base files on a fresh database. If an import is interrupted, inspect the reported collection and complete the missing records before starting the application. The image's `init.sh` and `init-demo.sh` target the standalone demo workflow. [Base seed script](../mongo_seed/init.sh)

```bash
MONGO_CID=$(docker ps -q --filter label=com.docker.swarm.service.name=mongo1)
SEEDS=mongo1:27017,mongo2:27017,mongo3:27017
ADMIN_URI="mongodb://$SEEDS/json_scada?replicaSet=rs1&authSource=admin"
SEED_DIR=/docker-entrypoint-initdb.d/mongo
docker exec -it "$MONGO_CID" mongosh "$ADMIN_URI" --username clusterAdmin \
  --file "$SEED_DIR/b_create-db.js"
for pair in realtimeData:realtime_data roles:roles users:users; do
  docker exec -it "$MONGO_CID" mongoimport --uri "$ADMIN_URI" --username clusterAdmin \
    --collection "${pair%:*}" --file "$SEED_DIR/${pair#*:}.json" --stopOnError || break
done
docker exec -it "$MONGO_CID" mongosh "$ADMIN_URI" --username clusterAdmin
```

In this shell, verify that the base tags, roles and login exist. Create **one** shared processor instance. Initial ownership goes to `node1` on host `scada1`. All three candidates use instance number 1. Exit `mongosh` after the insert succeeds.

```javascript
db.realtimeData.countDocuments({ _id: { $lt: 0 } })
db.roles.distinct("name")
db.users.countDocuments({ username: "admin" })
db.processInstances.insertOne({
  processName: "CS_DATA_PROCESSOR", processInstanceNumber: 1,
  enabled: true, logLevel: 1, nodeNames: ["node1", "node2", "node3"],
  activeNodeName: "node1", activeNodeKeepAliveTimeTag: new Date()
})
```

### 4. Deploy the PostgreSQL/TimescaleDB stack

Deploy the separate `historian` stack on the same three Swarm managers. Each host runs one persistent PostgreSQL 17/TimescaleDB member (`pg1`, `pg2`, `pg3`), one persistent etcd voter, and one HAProxy task. Patroni elects the primary. On the application overlay, **`pg-primary:5432`** is the Swarm service address for all three proxies. Each proxy checks Patroni's `/primary` on port 8008 and forwards SQL only to the member holding the leader lock. SQL, Patroni and etcd ports stay private to the overlays. [Patroni primary health check](https://patroni.readthedocs.io/en/latest/rest_api.html#health-check-endpoints) · [TimescaleDB HA image](https://hub.docker.com/r/timescale/timescaledb-ha)

The stack uses synchronous replication to one standby. With three healthy members, either surviving pair can resume writes after a single host loss and election of an eligible primary. If no synchronous standby is available, commits wait. Budget local disk for a full PostgreSQL copy, WAL, etcd and the SQL spool on **each** host, in addition to MongoDB. Reserve the historian's encrypted backend network for its services because the etcd members trust clients on that network. [Patroni replication modes](https://patroni.readthedocs.io/en/latest/replication_modes.html)

On `scada1`, set `SCADA_REPO` to your JSON-SCADA checkout. Run the following from the directory containing `scada-bootstrap` from step 2. Generate credentials once and back up the private bootstrap directory. The HMI and loaders receive only the application password file.

```bash
SCADA_REPO=/path/to/json-scada
(
  set -euC
  umask 077
  mkdir -m 700 scada-bootstrap/postgres
  cd scada-bootstrap/postgres
  openssl rand -hex 32 > superuser.key
  openssl rand -hex 32 > app.key
  repl_pw=$(openssl rand -hex 32)
  api_pw=$(openssl rand -hex 32)
  cat > auth.yml <<YAML
postgresql:
  authentication:
    superuser:
      username: postgres
      password: "$(cat superuser.key)"
    replication:
      username: replicator
      password: "$repl_pw"
restapi:
  authentication:
    username: patroni
    password: "$api_pw"
YAML
  docker secret create scada-patroni-auth auth.yml
  printf 'pg-primary:5432:json_scada:json_scada:%s\n' "$(cat app.key)" |
    docker secret create scada-pgpass -
)
docker stack deploy -c "$SCADA_REPO/conf-templates/swarm-postgres.yml" historian
docker stack services historian
```

Wait for the proxy service to reach `3/3` and each of the six stateful services to reach `1/1`. On `scada1`, run the following until Patroni lists one leader and two streaming standbys, including a synchronous standby. Each member's placement constraint keeps its volume on its original host.

```bash
PG_CID=$(docker ps -q --filter label=com.docker.swarm.service.name=historian_pg1)
docker exec "$PG_CID" patronictl -c /etc/scada-patroni list
```

**Initialize a fresh historian once**, after replication is ready. The command runs the project schema through the same writer address used by the HMI. It provisions the `json_scada` role with the generated password and leaves the optional Grafana role without a password. For a historian with existing data, restore or migrate its schema, TimescaleDB data and grants before pointing clients to it. An interrupted schema load can leave created databases and roles. Inspect the first SQL error before resuming.

```bash
(
  set -e -o pipefail
  {
    echo '\getenv app_password SCADA_BOOTSTRAP_PASSWORD'
    sed -e "s/WITH PASSWORD 'JSGrafana'/PASSWORD NULL/" \
        -e "s/WITH PASSWORD 'json_scada'/PASSWORD :'app_password'/" \
        "$SCADA_REPO/sql/create_tables.sql"
  } | PGPASSWORD="$(cat scada-bootstrap/postgres/superuser.key)" \
      SCADA_BOOTSTRAP_PASSWORD="$(cat scada-bootstrap/postgres/app.key)" \
      docker exec -i -e PGPASSWORD -e SCADA_BOOTSTRAP_PASSWORD "$PG_CID" \
        psql -X -w -v ON_ERROR_STOP=1 -h pg-primary -U postgres -d postgres
)
```

### 5. Start the redundant HMI, processors and SQL loaders

For a fresh deployment, run this block **once on each host**. It writes that host's `~/.config/json-scada/json-scada.conf` and creates a Swarm secret from the file. Enter the same `scadaApp` password on all three hosts. Each file names the same MongoDB replica set and gives its host a distinct SCADA identity. The 30-second MongoDB client timeout lets the processor restart a stalled change stream after primary loss. The processor can also reopen an idle stream when that timeout expires. [MongoDB Go driver operation timeout](https://www.mongodb.com/docs/drivers/go/current/connect/connection-options/csot/)

```bash
(
  set -eC
  umask 077
  case "$(hostname -s)" in
    scada1) node_name=node1 ;;
    scada2) node_name=node2 ;;
    scada3) node_name=node3 ;;
    *) echo "Unknown Swarm host: $(hostname -s)" >&2; exit 1 ;;
  esac
  read -rsp 'scadaApp hexadecimal password: ' APP_PASSWORD
  echo
  [[ "$APP_PASSWORD" =~ ^[0-9a-fA-F]{64}$ ]] || { echo 'Expected 64 hexadecimal characters.' >&2; exit 1; }

  config_dir="$HOME/.config/json-scada"
  mkdir -p -m 700 "$config_dir"
  cat > "$config_dir/json-scada.conf" <<EOF
{
  "nodeName": "$node_name",
  "mongoDatabaseName": "json_scada",
  "mongoConnectionString": "mongodb://scadaApp:$APP_PASSWORD@mongo1:27017,mongo2:27017,mongo3:27017/json_scada?authSource=json_scada&replicaSet=rs1&readPreference=primary&w=majority&timeoutMS=30000"
}
EOF
  docker secret create "scada-conf${node_name#node}" "$config_dir/json-scada.conf"
)
```

Back on `scada1`, start the services after `docker secret ls` shows `scada-conf1`, `scada-conf2` and `scada-conf3`. Each HMI, processor and driver reads its host's configuration at `/run/secrets/json-scada.conf`. Swarm secrets are snapshots. For an existing Swarm deployment, add `timeoutMS=30000` to the replica-set URI in each host's file, create a versioned secret from it, and update that host's HMI, processor and drivers to mount the new secret at the same path.

The HMI reads MongoDB configuration from the node's file and SQL connection settings from the environment, which overrides any [`postgresqlConnectionString`](postgresql_connection.md) in that file. Each processor writes to its host's `scada-sqlN` volume. One `process_pg_sql all` loader per volume delivers both queues to `pg-primary` and retries transient connection failures. During an election, an in-flight HMI query can fail. The pool opens its next connection through the same service address. Files on an offline host drain when that host returns. Monitor free space on each spool. [SQL loader behavior](../src/process_pg_sql/README.md)

On `scada1`, define the SQL client options and TCP settings in Bash. The TCP settings apply inside each client container. They bound how long a connection can stall when a database or HAProxy host disappears, so a MongoDB change stream or SQL queue can reconnect and resume.

```bash
pg_client=(
  --env PGHOST=pg-primary --env PGPORT=5432
  --env PGDATABASE=json_scada --env PGUSER=json_scada
  --env PGPASSFILE=/run/secrets/scada.pgpass
  --secret "source=scada-pgpass,target=scada.pgpass,uid=$SCADA_UID,mode=0400"
)
scada_sysctls=(
  net.ipv4.tcp_keepalive_time=10 net.ipv4.tcp_keepalive_intvl=5
  net.ipv4.tcp_keepalive_probes=3 net.ipv4.tcp_retries2=6
)
scada_tcp=()
scada_tcp_update=()
for setting in "${scada_sysctls[@]}"; do
  scada_tcp+=(--sysctl "$setting")
  scada_tcp_update+=(--sysctl-add "$setting")
done
```

For a fresh deployment, create the HMI and processors. The explicit HMI launcher and processor commands start only those processes inside their respective containers.

```bash
for i in 1 2 3; do
  config="source=scada-conf$i,target=json-scada.conf,uid=$SCADA_UID,mode=0400"
  docker service create --detach --name "web$i" --constraint "node.hostname==scada$i" \
    --network scada-net --user jsonscada --secret "$config" "${pg_client[@]}" "${scada_tcp[@]}" \
    --env JS_CONFIG_FILE=/run/secrets/json-scada.conf --env JS_IP_BIND=0.0.0.0 \
    --secret "source=scada-jwt,target=/app/json-scada/conf/jwt.secret,uid=$SCADA_UID,mode=0400" \
    --publish published=8080,target=8080,protocol=tcp,mode=host \
    "$SCADA_IMAGE" /app/json-scada/platform-ubuntu/start_server_realtime_auth.sh

  docker service create --detach --name "processor$i" --constraint "node.hostname==scada$i" \
    --network scada-net --user jsonscada --secret "$config" --no-healthcheck "${scada_tcp[@]}" \
    --mount "type=volume,source=scada-sql$i,target=/app/json-scada/sql" \
    --env JS_CSDATAPROC_SQL_FILES_PATH=/app/json-scada/sql \
    "$SCADA_IMAGE" /app/json-scada/bin/cs_data_processor 1 1 /run/secrets/json-scada.conf
done
docker service ls
```

If the HMI and processors already run from the earlier Swarm setup, keep their per-node MongoDB configurations and spool volumes. After the historian contains the required data, apply the SQL and TCP options to the existing services. Swarm recreates one task at a time.

```bash
for i in 1 2 3; do
  docker service update --detach=false "${scada_tcp_update[@]}" \
    --env-add PGHOST=pg-primary --env-add PGPORT=5432 \
    --env-add PGDATABASE=json_scada --env-add PGUSER=json_scada \
    --env-add PGPASSFILE=/run/secrets/scada.pgpass \
    --secret-add "source=scada-pgpass,target=scada.pgpass,uid=$SCADA_UID,mode=0400" "web$i" || break
  docker service update --detach=false "${scada_tcp_update[@]}" "processor$i" || break
done
```

Run one loader per host. If `pgloader1`, `pgloader2` and `pgloader3` already use `pg-primary`, update each with `docker service update --detach=false "${scada_tcp_update[@]}" pgloaderN`, using its actual service name. To deploy the loaders for the first time, use the commands below after removing any previous consumers of the same spools.

```bash
for i in 1 2 3; do
  docker service create --detach --name "pgloader$i" --constraint "node.hostname==scada$i" \
    --network scada-net --user jsonscada --no-healthcheck "${pg_client[@]}" "${scada_tcp[@]}" \
    --mount "type=volume,source=scada-sql$i,target=/app/json-scada/sql" \
    --env JS_PGSQL_DIR=/app/json-scada/sql \
    "$SCADA_IMAGE" node /app/json-scada/src/process_pg_sql/index.js all 1
done
```

On each host, verify the running HMI's identity. The command prints only `nodeName`. Expect `node1` on `scada1`, `node2` on `scada2` and `node3` on `scada3`.

```bash
host_name=$(hostname -s)
web_cid=$(docker ps -q --filter "label=com.docker.swarm.service.name=web${host_name#scada}")
docker exec "$web_cid" node -p 'JSON.parse(require("fs").readFileSync(process.env.JS_CONFIG_FILE, "utf8")).nodeName'
```

From that same HMI task, verify the configured hostname, the server currently answering it, and the TimescaleDB extension. Expect `pg-primary`, a server IP, `in_recovery = f`, and an extension version.

```bash
docker exec "$web_cid" printenv PGHOST
docker exec "$web_cid" psql -X -w -c "SELECT inet_server_addr(), pg_is_in_recovery() AS in_recovery, extversion FROM pg_extension WHERE extname = 'timescaledb'"
```

The published port goes directly to the local HMI. Configure your redundant HTTPS reverse proxy or load balancer with the three private `IP:8080` backends, HTTP health checks on `/` and WebSocket upgrade support. Forward the original host and set `X-Forwarded-Proto: https`. Use one stable HTTPS hostname for operators. During commissioning restrict access, sign in with the seeded **HMI** account `admin` / `jsonscada`, and change its password before enabling operator access. Verify that the same login can read tags through each backend. Distribute custom SVGs and other filesystem assets to every HMI replica when you publish changes.

### 6. Add a redundant acquisition instance

For each field connection, choose a driver that supports JSON-SCADA active/standby operation. For example, in AdminUI create one enabled `IEC60870-5-104` driver instance numbered `1` with `nodeNames` set to `node1`, `node2`, `node3`. Create its protocol connection under the same driver and instance number, set the field endpoint and addressing, and enable it. All three hosts need a route to the endpoint. Use a simulator for commissioning and keep commands disabled during failover testing. [IEC 60870 driver configuration](../src/iec60870-5/README.md)

Launch that same logical instance on all three hosts. Swarm owns the service lifecycle. Adding a database record in AdminUI alone does not deploy a Swarm service.

If these driver services already exist, apply the TCP settings with `docker service update --detach=false "${scada_tcp_update[@]}" iec104clientN` for each service. For a fresh deployment, use the following commands.

```bash
for i in 1 2 3; do
  docker service create --detach --name "iec104client$i" --constraint "node.hostname==scada$i" \
    --network scada-net --user jsonscada --no-healthcheck "${scada_tcp[@]}" \
    --secret "source=scada-conf$i,target=json-scada.conf,uid=$SCADA_UID,mode=0400" \
    "$SCADA_IMAGE" /app/json-scada/bin/iec104client 1 1 /run/secrets/json-scada.conf
done
```

### 7. Demonstrate failover and recovery

1. From a manager, check `docker node ls` and `docker service ls`. From a MongoDB container, open the authenticated `mongosh "$ADMIN_URI"` session as in step 3. Record the MongoDB primary, active processor and active driver. Run the following queries twice a few seconds apart. The active timestamps should advance. The database primary and the active SCADA node can be different hosts.

   ```javascript
   rs.status().members.map(m => [m.name, m.stateStr, m.optimeDate])
   db.processInstances.findOne(
     { processName: "CS_DATA_PROCESSOR", processInstanceNumber: 1 },
     { activeNodeName: 1, activeNodeKeepAliveTimeTag: 1 })
   db.protocolDriverInstances.findOne(
     { protocolDriver: "IEC60870-5-104", protocolDriverInstanceNumber: 1 },
     { activeNodeName: 1, activeNodeKeepAliveTimeTag: 1 })
   ```

2. In a maintenance window, take **one** host offline, starting with the host of the current primary. Connect from a surviving manager and use the local `mongo2` or `mongo3` container ID as appropriate. Reuse the three-host `ADMIN_URI`. Verify that the two survivors elect a primary and that this write to a commissioning collection succeeds with majority acknowledgement.

   ```javascript
   db.commissioning.updateOne(
     { _id: "swarm-failover" }, { $set: { checkedAt: new Date() } },
     { upsert: true, writeConcern: { w: "majority", wtimeout: 10000 } })
   ```

3. Through the stable HMI URL, confirm that the session still works and a simulator point receives fresh timestamps. If the failed host owned a processor or driver, wait for its heartbeat timeout, then confirm ownership and advancing timestamps on a survivor. Check the driver logs and simulator for a single active acquisition path.
4. Bring the host back with its original hostname and disk. Wait for its services to return to `1/1`, one `PRIMARY` plus two `SECONDARY` members, and comparable `optimeDate` values. The returning processor or driver should recognize the current owner. If the first test did not exercise SCADA takeover, repeat with the active acquisition host **after** all three members have caught up. Remove the commissioning document after testing.
5. Keep a restorable database backup and copies of the deployment digest, credentials and site assets off the cluster. For maintenance, service one host at a time and verify replication and acquisition before proceeding to the next. A replacement disk needs a MongoDB member resync from a healthy peer. Preserve the member's service name and use the existing replica-set configuration.

#### Prove historian promotion through the writer hostname

1. While all three hosts are healthy, record the Patroni leader (step 4) and the SQL server address from a **different** host's HMI (step 5). Pick a simulator tag that produces historian samples. Confirm recent rows in `hist` and a draining queue in `docker service logs pgloaderN` on the active processor host.
2. In a maintenance window take just the Patroni leader's host offline. The two surviving etcd voters retain quorum. From a surviving HMI, repeat the step 5 SQL query using the original service name. Expect a changed server address, `in_recovery = f`, and no change to `PGHOST`. Confirm that the simulator's historian writes resume after election and that a loader can replay queued files. For a direct check, run the following on that HMI host, supplying the simulator tag at the prompt.

   ```bash
   read -rp 'Historized simulator tag: ' TEST_TAG
   docker exec -i "$web_cid" psql -X -w -v tag="$TEST_TAG" <<'SQL'
   SELECT tag, time_tag, value FROM hist WHERE tag = :'tag' ORDER BY time_tag DESC LIMIT 5;
   SQL
   ```

3. Return the failed host with its original PostgreSQL and etcd volumes. Verify the former primary follows the new leader in `patronictl list`, all three members are healthy, and its local SQL queue drains before the next maintenance operation. Keep restorable PostgreSQL backups with WAL and etcd snapshots off-cluster.
