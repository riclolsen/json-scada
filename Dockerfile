# Based on Ubuntu 24.04 with all required services for JSON-SCADA
# Build context should be the PROJECT ROOT (one level up from demo-docker)
# Build command: sudo docker build --pull --no-cache -t json-scada:latest -f Dockerfile .
# Run command: sudo docker run -p 80:80 -p 9000:9000 -p 4840:4840 -p 2404:2404 -p 20000:20000 -i -t json-scada:latest
#
# Build on Ubuntu 24.04 throughout. The final stage copies the prepared
# filesystem once, without retaining package-install or uncompressed layers.
# Increase PACK_JOBS for faster builds on hosts with extra RAM.
# ==============================================================================

# ==============================================================================
# BUILDER STAGE
# ==============================================================================
FROM ubuntu:24.04 AS builder

ENV DEBIAN_FRONTEND=noninteractive
ENV TZ=UTC

# Target architecture (amd64, arm64), set automatically by BuildKit/buildx.
# Falls back to the build host architecture on the legacy builder.
ARG TARGETARCH

RUN apt update && apt install -y \
    build-essential \
    openjdk-21-jdk-headless \
    maven \
    cmake \
    libsasl2-dev \
    libssl-dev \
    libzstd-dev \
    libsnappy-dev \
    libsqlite3-dev \
    libpcap-dev \
    python3 \
    python3-venv \
    curl \
    wget \
    gnupg \
    ca-certificates \
    git \
    unzip \
    && rm -rf /var/lib/apt/lists/*

# Node.js 24
RUN curl -fsSL https://deb.nodesource.com/setup_24.x | bash - \
    && apt install -y nodejs \
    && npm install -g npm@latest \
    && rm -rf /var/lib/apt/lists/*

# Go
ENV GO_VERSION=1.27.1
RUN ARCH=${TARGETARCH:-$(dpkg --print-architecture)} \
    && wget https://go.dev/dl/go${GO_VERSION}.linux-${ARCH}.tar.gz \
    && tar -C /usr/local -xzf go${GO_VERSION}.linux-${ARCH}.tar.gz \
    && rm go${GO_VERSION}.linux-${ARCH}.tar.gz

ENV PATH=$PATH:/usr/local/go/bin
ENV GOPATH=/go
ENV PATH=$PATH:$GOPATH/bin

# Set environment for builds
ENV NODE_OPTIONS=--max-old-space-size=10000
ENV GO111MODULE=auto
ENV CGO_ENABLED=1

WORKDIR /app/json-scada
COPY ./src/ /app/json-scada/src/

# src/svgedit is a git submodule: a checkout made without --recursive leaves it
# empty and its build below would only fail late, so refuse the build here with
# an actionable message instead of shipping an image without the SVG editor.
RUN test -f /app/json-scada/src/svgedit/package.json || ( \
      echo "ERROR: src/svgedit is empty (git submodule not initialized)." >&2; \
      echo "       Run 'git submodule update --init --recursive' and build again." >&2; \
      exit 1 )

RUN mkdir -p /app/json-scada/bin

# ==============================================================================
# BUILD GO PROJECTS
# ==============================================================================
# Build calculations
RUN cd src/calculations/ && \
    go mod tidy && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/calculations

# Build cs_data_processor in Go
RUN cd src/cs_data_processor-go/ && \
    go mod tidy && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/cs_data_processor

# Build IEC 60870-5 drivers
RUN cd src/iec60870-5 && \
    go mod tidy && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/iec104client ./cmd/iec104client && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/iec104server ./cmd/iec104server && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/iec101client ./cmd/iec101client && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/iec101server ./cmd/iec101server && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/iec103client ./cmd/iec103client

# Build the IEC61850 client in Go
RUN cd src/iec61850/iec61850_client/ && \
    go mod tidy && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/iec61850_client

# Build the IEC61850 server in Go
RUN cd src/iec61850/iec61850_server/ && \
    go mod tidy && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/iec61850_server

# Build OPC-UA client in Go
RUN cd src/OPC-UA-Client-Go/ && \
    go mod tidy && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/opcua-client

# Build DNP3 client and server in Go
RUN cd src/dnp3-go && \
    go mod tidy && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/dnp3-client ./cmd/dnp3client && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/dnp3-server ./cmd/dnp3server

# Build Modbus client and server in Go (services modbusclient/modbusserver)
RUN cd src/modbus-go && \
    go mod tidy && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/modbus-client ./cmd/modbusclient && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/sunspec-client ./cmd/sunspecclient && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/modbus-server ./cmd/modbusserver

# Build the BACnet/IP client in Go (service bacnetclient)
RUN cd src/bacnet-go && \
    go mod tidy && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/bacnet-client ./cmd/bacnetclient

# Build the Beckhoff ADS client in Go (service adsclient)
RUN cd src/ads-go && \
    go mod tidy && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/ads-client ./cmd/adsclient

# Build the Siemens S7 client in Go (service s7client)
RUN cd src/s7-go && \
    go mod tidy && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/s7-client ./cmd/s7client

# Build the TELEGRAF driver in Go (service telegraf_manager); it runs the telegraf of the image
RUN cd src/telegraf-go && \
    go mod tidy && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/telegraf-manager ./cmd/telegrafmanager

# Build the MQTT driver in Go (service mqttclient)
RUN cd src/mqtt-go && \
    go mod tidy && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/mqtt-client ./cmd/mqttclient

# Build the Sparkplug B driver in Go (service sparkplugbclient)
RUN cd src/sparkplugb-go && \
    go mod tidy && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/sparkplugb-client ./cmd/sparkplugbclient

# Build the FTP/FTPS/SFTP file transfer client in Go (service ftpsftpclient)
RUN cd src/ftp-sftp-go && \
    go mod tidy && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/ftp-sftp-client ./cmd/ftpsftpclient

# Build the IEC 61131-3 soft-PLC driver in Go (service iec61131runtime)
RUN cd src/iec61131-go && \
    go mod tidy && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/iec61131-runtime ./cmd/iec61131runtime

# Build the alarm analytics service in Go (service alarm_analytics)
RUN cd src/alarm-analytics && \
    go mod tidy && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/alarm-analytics ./cmd/alarm-analytics

# Copy ICCP client and server to bin
RUN ARCH=${TARGETARCH:-$(dpkg --print-architecture)} && \
    cd src/iccp/iccp-server && \
    cp iccp-server-linux-${ARCH} /app/json-scada/bin/iccp-server && \
    chmod +x /app/json-scada/bin/iccp-server

RUN ARCH=${TARGETARCH:-$(dpkg --print-architecture)} && \
    cd src/iccp/iccp-client && \
    cp iccp-client-linux-${ARCH} /app/json-scada/bin/iccp-client && \
    chmod +x /app/json-scada/bin/iccp-client

# Grafana MCP server (proxied by mcp-json-scada-db as its grafana_* tools)
ARG MCP_GRAFANA_VERSION=2.10.0
RUN ARCH=${TARGETARCH:-$(dpkg --print-architecture)} && \
    case "$ARCH" in amd64) GARCH=x86_64 ;; arm64) GARCH=arm64 ;; *) echo "no mcp-grafana for $ARCH" && exit 1 ;; esac && \
    BASE=https://github.com/grafana/mcp-grafana/releases/download/v${MCP_GRAFANA_VERSION} && \
    TGZ=mcp-grafana_Linux_${GARCH}.tar.gz && \
    mkdir -p /tmp/mcp-grafana && cd /tmp/mcp-grafana && \
    curl -fsSLO "$BASE/$TGZ" && curl -fsSLO "$BASE/mcp-grafana_${MCP_GRAFANA_VERSION}_checksums.txt" && \
    grep " $TGZ\$" "mcp-grafana_${MCP_GRAFANA_VERSION}_checksums.txt" | sha256sum -c - && \
    tar xzf "$TGZ" mcp-grafana && \
    install -m 0755 mcp-grafana /app/json-scada/bin/mcp-grafana && \
    cd / && rm -rf /tmp/mcp-grafana

# PLC4J client (Java)
RUN cd src/plc4j-client && \
    mvn -B -ntp -DskipTests package && \
    cp target/plc4j-client.jar ../../bin/ && \
    cp plc4j-client.sh ../../bin/ && \
    chmod +x ../../bin/plc4j-client.sh

# ==============================================================================
# BUILD NODE.JS PROJECTS
# ==============================================================================
RUN cd src/cs_data_processor && npm install \
    && cd ../cs_custom_processor && npm install && npm run build && npm prune --omit=dev \
    && cd ../config_server_for_excel && npm install \
    && cd ../grafana_alert2event && npm install \
    && cd ../demo_simul && npm install \
    && cd ../updateUser && npm install \
    && cd ../alarm_beep && npm install \
    && cd ../node-red-driver && npm install && npm run build && npm prune --omit=dev \
    && cd ../n8n-client && npm install \
    && cd ../uns-publisher && npm install \
    && cd ../carbone-reports && npm install \
    && cd ../backup-mongo && npm install \
    && cd ../mongofw && npm install \
    && cd ../mongowr && npm install \
    && cd ../server_realtime_auth && npm install \
    && cd ../camera-onvif && npm install \
    && cd ../oshmi2json && npm install \
    && cd ../process_pg_sql && npm install \
    && cd ../OPC-UA-Server && npm install \
    && cd ../mqtt-sparkplug && npm install \
    && cd ../mcp-json-scada-db && npm install && npm run build && npm prune --omit=dev \
    && cd ../AdminUI && npm install && VITE_DBX=true npm run build && rm -rf node_modules \
    && cd ../svgedit && npm install && npm run build \
    && test -f dist/editor/index.html && rm -rf node_modules

# Astro static builds of the custom-development apps. Under QEMU (arm64 image
# built on an x86-64 host) astro can hang for good after Vite finishes, so each
# build runs with one libuv thread and is retried once after a 10-minute timeout.
RUN export UV_THREADPOOL_SIZE=1 ASTRO_TELEMETRY_DISABLED=1 \
    && for app in advanced_dashboard transformer_with_command substation-3d-kor1 level-control-3d; do \
         cd /app/json-scada/src/custom-developments/$app \
         && npm install \
         && { timeout -k 30 600 npm run build || timeout -k 30 600 npm run build; } \
         && test -f dist/index.html && rm -rf node_modules \
         || exit 1; \
       done

# ==============================================================================
# NODE-RED RUNTIME (optional)
# ==============================================================================
# Local Node-RED plus the JSON-SCADA palette, installed where the nodered_runtime
# supervisor program expects them. The program is autostart=false: start it from
# supervisorctl when the container should host its own Node-RED. The NODE-RED
# protocol driver (nodered_driver) works against a remote Node-RED as well.
RUN mkdir -p /app/json-scada/nodered-runtime \
    && npm install --prefix /app/json-scada/nodered-runtime \
       node-red node-red-contrib-jsonscada \
    && test -f /app/json-scada/nodered-runtime/node_modules/node-red/red.js

# ==============================================================================
# CIM-EMS DRIVER (Python)
# ==============================================================================
# Virtual environment in src/cim-ems/.venv with the pinned pypowsybl and
# pandapower, built at its final path: it runs on the python3 of the final
# image (same base). amd64 only: pypowsybl publishes no Linux ARM64 wheel, so
# arm64 images ship without the driver (its supervisor program stays stopped).
RUN if [ "${TARGETARCH:-$(dpkg --print-architecture)}" = "amd64" ]; then \
         src/cim-ems/install.sh && test -x src/cim-ems/.venv/bin/python; \
       else echo "CIM-EMS skipped: no pypowsybl wheel for ${TARGETARCH}"; fi

# ==============================================================================
# Keep the installed drivers in bin/, without a second copy of the JAR or
# the ICCP binaries for both architectures in the final src/ layer.
RUN rm -rf src/plc4j-client/target \
    && rm src/iccp/iccp-client/iccp-client-linux-* src/iccp/iccp-server/iccp-server-linux-*

# Prepare writable displays before copying them into the runtime layer.
COPY ./svg/ /app/json-scada/svg/
RUN chmod -R o+w /app/json-scada/svg

# ==============================================================================
# DBX Web with embedded browser assets
FROM builder AS dbx
RUN set -eu; \
    case "${TARGETARCH:-$(dpkg --print-architecture)}" in \
      amd64) arch=x64; sha=d53cc9f53f70b3622246391e135dd34c1354167c6401f27776ef8e6bafb00a26 ;; \
      arm64) arch=arm64; sha=34a3e80a8e7dd99768cb4066bac6f0a5df3a9cfca63c1db920fb7e4f85f099d6 ;; \
      *) exit 1 ;; \
    esac; \
    mkdir /opt/dbx; cd /opt/dbx; \
    curl -fsSL --retry 3 "https://github.com/t8y2/dbx/releases/download/v0.6.83/DBX_0.6.83_${arch}-browser-static.tar.gz" -o /tmp/dbx.tgz; \
    echo "$sha  /tmp/dbx.tgz" | sha256sum -c -; \
    tar -xzf /tmp/dbx.tgz --strip-components=2 "dbx-linux-${arch}-browser-static/bin/dbx-web-bin"; \
    for file in LICENSE NOTICE; do curl -fsSL --retry 3 "https://raw.githubusercontent.com/t8y2/dbx/v0.6.83/$file" -o "$file"; done

# METABASE
# ==============================================================================
FROM builder AS metabase
RUN mkdir -p /app/json-scada/metabase \
    && wget -q --inet4-only https://downloads.metabase.com/v0.63.17.x/metabase.jar -O /app/json-scada/metabase/metabase.jar
COPY docker-metabase.py /opt/scada-image/metabase.py
RUN python3 -I /opt/scada-image/metabase.py pack

# ==============================================================================
# RUNTIME FILESYSTEM
# ==============================================================================
FROM ubuntu:24.04 AS runtime

# Prevent interactive prompts during package installation
ENV DEBIAN_FRONTEND=noninteractive
ENV TZ=UTC

ARG TARGETARCH

# ==============================================================================
# BASE SYSTEM PACKAGES AND RUNTIMES
# ==============================================================================
# Java runs Metabase and the PLC4J client; python3 runs the CIM-EMS venv.
# Keep Java font rendering, timezone data and archive support explicit.
RUN apt update && apt install -y --no-install-recommends \
    fontconfig fonts-dejavu-core libharfbuzz0b tzdata xz-utils \
    openjdk-21-jre-headless \
    python3 \
    sasl2-bin \
    ffmpeg \
    curl \
    wget \
    gnupg \
    lsb-release \
    ca-certificates \
    apt-transport-https \
    supervisor \
    unzip \
    nano \
    && rm -rf /var/lib/apt/lists/*

# ==============================================================================
# NODE.JS 24
# ==============================================================================
RUN curl -fsSL https://deb.nodesource.com/setup_24.x | bash - \
    && apt install -y nodejs \
    && npm install -g npm@latest \
    && npm cache clean --force \
    && rm -rf /var/lib/apt/lists/*

# ==============================================================================
# POSTGRESQL (Latest Stable/18) with TIMESCALEDB
# ==============================================================================
# Add PostgreSQL repository with modern keyring
RUN mkdir -p /etc/apt/keyrings \
    && wget --quiet -O - https://www.postgresql.org/media/keys/ACCC4CF8.asc | gpg --dearmor -o /etc/apt/keyrings/postgresql.gpg \
    && echo "deb [signed-by=/etc/apt/keyrings/postgresql.gpg] http://apt.postgresql.org/pub/repos/apt noble-pgdg main" > /etc/apt/sources.list.d/pgdg.list

# Add TimescaleDB repository with modern keyring
RUN wget --quiet -O - https://packagecloud.io/timescale/timescaledb/gpgkey | gpg --dearmor -o /etc/apt/keyrings/timescaledb.gpg \
    && echo "deb [signed-by=/etc/apt/keyrings/timescaledb.gpg] https://packagecloud.io/timescale/timescaledb/ubuntu/ noble main" > /etc/apt/sources.list.d/timescaledb.list

# Install PostgreSQL and TimescaleDB
RUN apt update \
    && apt install -y postgresql-18 postgresql-contrib-18 timescaledb-2-postgresql-18 \
    && rm -rf /var/lib/apt/lists/*

# Configure TimescaleDB
RUN echo "shared_preload_libraries = 'timescaledb'" >> /etc/postgresql/*/main/postgresql.conf || true

# Create PostgreSQL data directory
RUN mkdir -p /var/run/postgresql && chown -R postgres:postgres /var/run/postgresql

# ==============================================================================
# MONGODB 9
# ==============================================================================
RUN curl -fsSL https://www.mongodb.org/static/pgp/server-9.asc | gpg --dearmor -o /usr/share/keyrings/mongodb-server-9.gpg \
    && echo "deb [arch=amd64,arm64 signed-by=/usr/share/keyrings/mongodb-server-9.gpg] https://repo.mongodb.org/apt/ubuntu noble/mongodb-org/9.0 multiverse" > /etc/apt/sources.list.d/mongodb-org-9.0.list \
    && apt update \
    && apt install -y mongodb-org \
    && rm -rf /var/lib/apt/lists/*

# Create MongoDB data directory
RUN mkdir -p /data/db && chown -R mongodb:mongodb /data/db || mkdir -p /data/db

# ==============================================================================
# GRAFANA (Latest)
# ==============================================================================
RUN mkdir -p /etc/apt/keyrings/ \
    && wget -q -O - https://apt.grafana.com/gpg.key | gpg --dearmor > /etc/apt/keyrings/grafana.gpg \
    && echo "deb [signed-by=/etc/apt/keyrings/grafana.gpg] https://apt.grafana.com stable main" > /etc/apt/sources.list.d/grafana.list \
    && apt update \
    && apt install -y grafana \
    && for dir in /usr/share/grafana/data/plugins-bundled /var/lib/grafana/plugins-bundled; do \
         test -s "$dir/grafana-postgresql-datasource/plugin.json" \
         && find "$dir" -mindepth 1 -maxdepth 1 ! -name grafana-postgresql-datasource -exec rm -rf -- {} + \
         || exit 1; \
       done \
    && rm -rf /var/lib/apt/lists/*

# ==============================================================================
# TELEGRAF (Latest)
# ==============================================================================
RUN mkdir -p /etc/apt/keyrings \
    && wget -q -O - https://repos.influxdata.com/influxdata-archive.key | gpg --dearmor -o /etc/apt/keyrings/influxdata-archive.gpg \
    && echo "deb [signed-by=/etc/apt/keyrings/influxdata-archive.gpg] https://repos.influxdata.com/debian stable main" > /etc/apt/sources.list.d/influxdata.list \
    && apt update \
    && apt install -y telegraf \
    && rm -rf /var/lib/apt/lists/*

# ==============================================================================
# NGINX (Latest)
# ==============================================================================
RUN apt update \
    && apt install -y nginx \
    && rm -rf /var/lib/apt/lists/*

# ==============================================================================
# CREATE DIRECTORIES AND SET PERMISSIONS
# ==============================================================================
RUN mkdir -p /var/log/supervisor \
    && mkdir -p /app \
    && mkdir -p /var/lib/grafana \
    && mkdir -p /var/log/grafana \
    && mkdir -p /var/log/nginx \
    && mkdir -p /var/log/mongodb \
    && mkdir -p /var/log/postgresql

# ==============================================================================
# PROJECT FILES (built in the builder stage) AND DATA
# ==============================================================================
# Kept for the node processes, as in images built before the two stages.
ENV NODE_OPTIONS=--max-old-space-size=10000

RUN ln -s /app /home/jsonscada \
    && useradd nginx \
    && useradd jsonscada

WORKDIR /app/json-scada

COPY --from=builder /app/json-scada/src/ /app/json-scada/src/
COPY --from=builder /app/json-scada/bin/ /app/json-scada/bin/
COPY --from=builder /app/json-scada/nodered-runtime/ /app/json-scada/nodered-runtime/
COPY --from=builder /app/json-scada/svg/ /app/json-scada/svg/
RUN chmod o+w /app/json-scada/svg \
    && chown -R jsonscada /app/json-scada/src/custom-developments
COPY ./.agents/skills/ /app/json-scada/.agents/skills/
# maintenance scripts run by server_realtime_auth (project export/import, restarts)
COPY --chmod=755 ./platform-linux/export_project.sh ./platform-linux/import_project.sh ./platform-linux/restart_processes.sh ./platform-linux/restart_protocols.sh /app/json-scada/platform-linux/
# project export/import work folder, written by those scripts as the service user
RUN install -d -o jsonscada -m 700 /app/json-scada/tmp
RUN mkdir -p /app/json-scada/log
# offline storage of the UNS publisher, which runs as the service user
RUN install -d -o jsonscada -m 700 /app/json-scada/log/uns-spool

# ==============================================================================
# DATABASE INITIALIZATION AND CONFIGURATION
# ==============================================================================
# Set database environment variables
ENV MONGO_INITDB_DATABASE=json_scada
ENV PGDATABASE=json_scada
ENV PGUSER=postgres
ENV PGHOST=localhost
ENV PGPORT=5432

COPY ./platform-ubuntu/postgresql.conf /etc/postgresql/18/main/postgresql.conf
COPY ./platform-ubuntu/pg_hba.conf /etc/postgresql/18/main/pg_hba.conf

COPY ./platform-ubuntu/alarm_analytics.ini /etc/supervisor/conf.d/alarm_analytics.ini
COPY ./platform-ubuntu/calculations.ini /etc/supervisor/conf.d/calculations.ini
COPY ./platform-ubuntu/cim_ems.ini /etc/supervisor/conf.d/cim_ems.ini
COPY ./platform-ubuntu/cim_ems_demo_field.ini /etc/supervisor/conf.d/cim_ems_demo_field.ini
COPY ./platform-ubuntu/config_server_excel.ini /etc/supervisor/conf.d/config_server_excel.ini
COPY ./platform-ubuntu/cs_custom_processor.ini /etc/supervisor/conf.d/cs_custom_processor.ini
COPY ./platform-ubuntu/cs_data_processor.ini /etc/supervisor/conf.d/cs_data_processor.ini
COPY ./platform-ubuntu/iccp_client.ini /etc/supervisor/conf.d/iccp_client.ini
COPY ./platform-ubuntu/iccp_server.ini /etc/supervisor/conf.d/iccp_server.ini
COPY ./platform-ubuntu/iec103client.ini /etc/supervisor/conf.d/iec103client.ini
COPY ./platform-ubuntu/iec104client.ini /etc/supervisor/conf.d/iec104client.ini
COPY ./platform-ubuntu/iec61131runtime.ini /etc/supervisor/conf.d/iec61131runtime.ini
# The demo connection and its deployed project must be seeded before the PLC starts.
RUN sed -i 's|^command=\(.*\)|command=/bin/sh -c "until test -f /app/db_initialized; do sleep 2; done; exec \1"|' /etc/supervisor/conf.d/iec61131runtime.ini
COPY ./platform-ubuntu/iec104server.ini /etc/supervisor/conf.d/iec104server.ini
COPY ./platform-ubuntu/iec101client.ini /etc/supervisor/conf.d/iec101client.ini
COPY ./platform-ubuntu/iec101server.ini /etc/supervisor/conf.d/iec101server.ini
COPY ./platform-ubuntu/iec61850client.ini /etc/supervisor/conf.d/iec61850client.ini
COPY ./platform-ubuntu/iec61850server.ini /etc/supervisor/conf.d/iec61850server.ini
COPY ./platform-ubuntu/onvif.ini /etc/supervisor/conf.d/onvif.ini
COPY ./platform-ubuntu/metabase.ini /etc/supervisor/conf.d/metabase.ini
COPY ./platform-ubuntu/grafana_server.ini /etc/supervisor/conf.d/grafana_server.ini
# The database settings of Grafana and Metabase are image variables (see the
# final stage): a supervisor environment= line would win over docker run --env.
RUN cd /etc/supervisor/conf.d \
    && sed -i 's/,GF_DATABASE_[A-Z_]*="[^"]*"//g' grafana_server.ini \
    && sed -i 's/MB_DB_[A-Z_]*=[^,]*,//g' metabase.ini \
    && ! grep -E 'GF_DATABASE_|MB_DB_' grafana_server.ini metabase.ini
COPY ./platform-ubuntu/dnp3_client.ini /etc/supervisor/conf.d/dnp3_client.ini
COPY ./platform-ubuntu/dnp3_server.ini /etc/supervisor/conf.d/dnp3_server.ini
COPY ./platform-ubuntu/mcp_server.ini /etc/supervisor/conf.d/mcp_server.ini
COPY ./platform-ubuntu/modbusclient.ini /etc/supervisor/conf.d/modbusclient.ini
COPY ./platform-ubuntu/sunspecclient.ini /etc/supervisor/conf.d/sunspecclient.ini
COPY ./platform-ubuntu/bacnetclient.ini /etc/supervisor/conf.d/bacnetclient.ini
COPY ./platform-ubuntu/s7client.ini /etc/supervisor/conf.d/s7client.ini
COPY ./platform-ubuntu/adsclient.ini /etc/supervisor/conf.d/adsclient.ini
COPY ./platform-ubuntu/mqttclient.ini /etc/supervisor/conf.d/mqttclient.ini
COPY ./platform-ubuntu/sparkplugbclient.ini /etc/supervisor/conf.d/sparkplugbclient.ini
COPY ./platform-ubuntu/ftpsftpclient.ini /etc/supervisor/conf.d/ftpsftpclient.ini
COPY ./platform-ubuntu/modbusserver.ini /etc/supervisor/conf.d/modbusserver.ini
COPY ./platform-ubuntu/mongofw.ini /etc/supervisor/conf.d/mongofw.ini
COPY ./platform-ubuntu/mongowr.ini /etc/supervisor/conf.d/mongowr.ini
COPY ./platform-ubuntu/mqtt-sparkplug.ini /etc/supervisor/conf.d/mqtt-sparkplug.ini
COPY ./platform-ubuntu/n8nclient.ini /etc/supervisor/conf.d/n8nclient.ini
COPY ./platform-ubuntu/unspublisher.ini /etc/supervisor/conf.d/unspublisher.ini
COPY ./platform-ubuntu/nodered_driver.ini /etc/supervisor/conf.d/nodered_driver.ini
COPY ./platform-ubuntu/nodered_runtime.ini /etc/supervisor/conf.d/nodered_runtime.ini
COPY ./platform-ubuntu/opcua_client.ini /etc/supervisor/conf.d/opcua_client.ini
COPY ./platform-ubuntu/opcua_server.ini /etc/supervisor/conf.d/opcua_server.ini
#COPY ./platform-ubuntu/plc4xclient.ini /etc/supervisor/conf.d/plc4xclient.ini
COPY ./platform-ubuntu/plc4jclient.ini /etc/supervisor/conf.d/plc4jclient.ini
COPY ./platform-ubuntu/process_pg_hist.ini /etc/supervisor/conf.d/process_pg_hist.ini
COPY ./platform-ubuntu/process_pg_rtdata.ini /etc/supervisor/conf.d/process_pg_rtdata.ini
COPY ./platform-ubuntu/server_realtime_auth.ini /etc/supervisor/conf.d/server_realtime_auth.ini

# Launcher that gives server_realtime_auth a JWT signing secret unique to this
# container instead of the public default from the repository (see the script).
COPY ./platform-ubuntu/start_server_realtime_auth.sh /app/json-scada/platform-ubuntu/start_server_realtime_auth.sh

# Launcher that gives the Node-RED runtime a credential secret unique to this
# container instead of the public default from the repository (see the script).
COPY ./platform-ubuntu/start_nodered_runtime.sh /app/json-scada/platform-ubuntu/start_nodered_runtime.sh
COPY ./platform-ubuntu/telegraf_manager.ini /etc/supervisor/conf.d/telegraf_manager.ini
COPY ./platform-ubuntu/nginx.conf /etc/nginx/nginx.conf
COPY ./platform-ubuntu/json_scada_http_open.conf /etc/nginx/conf.d/json_scada_http.conf
COPY ./platform-ubuntu/json_scada_https.conf /etc/nginx/conf.d/json_scada_https.conf

# Create necessary directories
RUN mkdir -p /docker-entrypoint-initdb.d/mongo \
    && mkdir -p /docker-entrypoint-initdb.d/postgres \
    && mkdir -p /app/json-scada/conf/supervisor.d \
    && mkdir -p /app/json-scada/log \
    && mkdir -p /app/json-scada/files \
    && mkdir -p /app/json-scada/sql

# Copy initialization scripts and data (relative to project root context)
COPY ./demo-docker/mongo_seed/files/ /docker-entrypoint-initdb.d/mongo/
COPY ./mongo_seed/ /docker-entrypoint-initdb.d/mongo/
COPY ./demo-docker/conf/ /app/json-scada/conf/
COPY ./conf-templates/json-scada.json /app/json-scada/conf/json-scada.json
# The all-in-one stack connects to its own PostgreSQL as the superuser.
RUN sed -i 's#postgresql://json_scada@#postgresql://postgres@#' /app/json-scada/conf/json-scada.json \
    && grep -q 'postgresql://postgres@127.0.0.1' /app/json-scada/conf/json-scada.json
# Node-RED settings and user directory for the nodered_runtime program. userDir
# holds flows/credentials, so it lives under conf/ (a volume) and must be
# writable by the service user - the chown of conf/ further below covers it.
COPY ./conf-templates/node-red-settings.js /app/json-scada/conf/node-red-settings.js
RUN mkdir -p /app/json-scada/conf/node-red
COPY --chown=jsonscada:root ./sql/ /app/json-scada/sql/

# The sql dir must be writable by the jsonscada service user: cs_data_processor
# writes pg_*.sql files there and src/process_pg_sql removes them after loading.
RUN chown jsonscada /app/json-scada/sql && chmod u+rwx /app/json-scada/sql

# Make scripts executable
RUN chmod +x /docker-entrypoint-initdb.d/mongo/*.sh \
    && chmod +x /app/json-scada/sql/*.sh \
    && chmod +x /app/json-scada/platform-ubuntu/start_server_realtime_auth.sh \
    && chmod +x /app/json-scada/platform-ubuntu/start_nodered_runtime.sh

# The JWT secret and the Node-RED credential secret are generated at first start
# inside conf/, so the service user must be able to write there.
RUN chown -R jsonscada /app/json-scada/conf

# Supervisor switches user without changing HOME. Give the OPC UA server a
# writable XDG config directory for node-opcua's certificate store.
RUN printf '\nenvironment=XDG_CONFIG_HOME="/app/json-scada/conf"\n' >> /etc/supervisor/conf.d/opcua_server.ini

# Create a master database initialization script
RUN echo '#!/bin/bash\n\
export POSTGRES_HOST_AUTH_METHOD=trust\n\
if [ -f /app/db_initialized ]; then\n\
  echo "Database already initialized."\n\
  exit 0\n\
fi\n\
# Wait for PostgreSQL to be ready\n\
until psql -h localhost -U postgres -w -d template1 -c "select 1" > /dev/null 2>&1; do\n\
  echo "Waiting for PostgreSQL..."\n\
  sleep 2\n\
done\n\
echo "PostgreSQL is ready, running init scripts..."\n\
/bin/psql -U postgres -h localhost -d template1 -w -f /app/json-scada/sql/create_tables.sql template1 \n\
/bin/psql -U postgres -h localhost -w -f /app/json-scada/sql/grafanaappdb.sql grafanaappdb \n\
/bin/psql -U postgres -h localhost -w -f /app/json-scada/sql/metabaseappdb.sql metabaseappdb \n\
\n\
# Wait for MongoDB to be ready\n\
until mongosh --host localhost --port 27017 --eval "db.adminCommand(\"ping\")" > /dev/null 2>&1; do\n\
  echo "Waiting for MongoDB..."\n\
  sleep 2\n\
done\n\
echo "MongoDB is ready, running init scripts..."\n\
# Run mongo initialization\n\
cd /docker-entrypoint-initdb.d/mongo && ./init.sh && ./init-demo.sh && touch /app/db_initialized\n\
' > /app/init_databases.sh && chmod +x /app/init_databases.sh

# ==============================================================================
# SUPERVISOR CONFIGURATION
# ==============================================================================
COPY --from=dbx /opt/dbx/ /opt/dbx/
COPY docker-dbx.py /opt/dbx/seed.py
RUN useradd --system --create-home --home-dir /var/lib/dbx dbx
COPY supervisord.conf /etc/supervisor/supervisord.conf
    
# Add swappiness to /etc/sysctl.conf for mongodb
RUN echo "vm.swappiness=1" >> /etc/sysctl.conf

# ==============================================================================
# PACK IMMUTABLE RUNTIME FILES
# ==============================================================================
# Use the builder's binutils without installing a compiler in the runtime.
FROM builder AS stripped
COPY --from=runtime /usr/share/grafana/bin/grafana /stripped/grafana
COPY --from=runtime /usr/lib/postgresql/18/lib/timescaledb*.so /stripped/pg/
RUN strip --strip-unneeded /stripped/grafana /stripped/pg/*.so

FROM runtime AS packed
COPY --from=stripped /stripped/grafana /usr/share/grafana/bin/grafana
COPY --from=stripped /stripped/pg/ /usr/lib/postgresql/18/lib/
ARG PACK_JOBS=4
COPY docker-pack.py /tmp/docker-pack.py
RUN mkdir -p /app/json-scada/metabase \
    && find /usr/share/grafana/public -name '*.js.map' -delete \
    && python3 -I /tmp/docker-pack.py && rm /tmp/docker-pack.py

FROM scratch
COPY --from=packed / /
COPY --from=metabase /opt/scada-image/ /opt/scada-image/
COPY docker-start.py /opt/scada-image/start.py

LABEL maintainer="JSON-SCADA"
LABEL description="Multi-service container with Node.js, Java, Python, PostgreSQL/TimescaleDB, MongoDB, Grafana, Telegraf, Nginx"

LABEL org.opencontainers.image.version="24.04"
# Keep Grafana from downloading the omitted plugins at startup.
ENV GF_PLUGINS_PREINSTALL_DISABLED=true
ENV DEBIAN_FRONTEND=noninteractive TZ=UTC NODE_OPTIONS=--max-old-space-size=10000
# Application databases of Grafana and Metabase (docs/postgresql_connection.md)
ENV GF_DATABASE_TYPE=postgres GF_DATABASE_NAME=grafanaappdb GF_DATABASE_HOST=127.0.0.1:5432 GF_DATABASE_USER=postgres
ENV MB_DB_TYPE=postgres MB_DB_DBNAME=metabaseappdb MB_DB_HOST=localhost MB_DB_PORT=5432 MB_DB_USER=postgres MB_DB_PASS=""
# No PG* variables here: they would override postgresqlConnectionString of
# json-scada.json (docs/postgresql_connection.md).
ENV MONGO_INITDB_DATABASE=json_scada

# ==============================================================================
# EXPOSE PORTS
# ==============================================================================
# Nginx
EXPOSE 80 443
# Server_Realtime_Auth
EXPOSE 8080
# PostgreSQL
EXPOSE 5432
# MongoDB
EXPOSE 27017
# Grafana
EXPOSE 3000
# Supervisor UI
EXPOSE 9000
# OPC-UA Server
EXPOSE 4840
# IEC104 Server
EXPOSE 2404
# DNP3 Server
EXPOSE 20000
# MCP server for AI assistants
EXPOSE 6001

# ==============================================================================
# PERSISTENCE
# ==============================================================================
# No VOLUME instruction: Docker would create anonymous volumes that are easy to
# orphan. Data stays in the container's writable layer; to keep it across
# container re-creation, mount named volumes (see docs/docker_image.md) on:
#   /var/lib/dbx
#   /var/lib/mongodb  /var/lib/postgresql  /var/lib/grafana
#   /app/json-scada/svg  /app/json-scada/conf  /etc

# ==============================================================================
# HEALTHCHECK
# ==============================================================================
HEALTHCHECK --interval=30s --timeout=10s --start-period=5m --retries=3 \
    CMD curl -f http://localhost:8080 || exit 1

# ==============================================================================
# ENTRYPOINT
# ==============================================================================
WORKDIR /app

ENTRYPOINT ["/usr/bin/python3", "-I", "/opt/scada-image/start.py"]
CMD ["/usr/bin/supervisord", "-c", "/etc/supervisor/supervisord.conf"]
