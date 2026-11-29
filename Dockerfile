# Based on Ubuntu 24.04 with all required services for JSON-SCADA
# Build context should be the PROJECT ROOT (one level up from demo-docker)
# Build command: sudo docker build --pull --no-cache -t json-scada:latest -f Dockerfile .
# Run command: sudo docker run -p 80:80 -p 9000:9000 -p 4840:4840 -p 2404:2404 -p 20000:20000 -i -t json-scada:latest
# ==============================================================================
FROM ubuntu:24.04

LABEL maintainer="JSON-SCADA"
LABEL description="Multi-service container with Node.js, .NET, Go, PostgreSQL/TimescaleDB, MongoDB, Grafana, Telegraf, Nginx"

# Prevent interactive prompts during package installation
ENV DEBIAN_FRONTEND=noninteractive
ENV TZ=UTC

# Target architecture (amd64, arm64), set automatically by BuildKit/buildx.
# Falls back to the build host architecture on the legacy builder.
ARG TARGETARCH

# ==============================================================================
# BASE SYSTEM PACKAGES AND BUILD TOOLS
# ==============================================================================
RUN apt update && apt -y install linux-generic linux-image-generic linux-headers-generic && \
    apt -y remove linux-generic-hwe-24.04 linux-image-generic-hwe-24.04 linux-headers-generic-hwe-24.04 && \
    apt install -y \
    build-essential \
    openjdk-21-jdk \
    maven \
    cmake \
    sasl2-bin \
    libsasl2-dev \
    libssl-dev \
    libzstd-dev \
    libsnappy-dev \
    libsqlite3-dev \
    ffmpeg \
    curl \
    wget \
    gnupg \
    lsb-release \
    ca-certificates \
    apt-transport-https \
    software-properties-common \
    supervisor \
    unzip \
    git \
    nano \
    && rm -rf /var/lib/apt/lists/*

# ==============================================================================
# NODE.JS 24
# ==============================================================================
RUN curl -fsSL https://deb.nodesource.com/setup_24.x | bash - \
    && apt install -y nodejs \
    && npm install -g npm@latest \
    && rm -rf /var/lib/apt/lists/*

# ==============================================================================
# .NET SDK 8
# ==============================================================================
RUN wget https://packages.microsoft.com/config/ubuntu/24.04/packages-microsoft-prod.deb -O packages-microsoft-prod.deb \
    && dpkg -i packages-microsoft-prod.deb \
    && rm packages-microsoft-prod.deb \
    && apt update \
    && apt install -y dotnet-sdk-8.0 \
    && rm -rf /var/lib/apt/lists/*

# ==============================================================================
# GOLANG
# ==============================================================================
ENV GO_VERSION=1.27.1
RUN ARCH=${TARGETARCH:-$(dpkg --print-architecture)} \
    && wget https://go.dev/dl/go${GO_VERSION}.linux-${ARCH}.tar.gz \
    && tar -C /usr/local -xzf go${GO_VERSION}.linux-${ARCH}.tar.gz \
    && rm go${GO_VERSION}.linux-${ARCH}.tar.gz

ENV PATH=$PATH:/usr/local/go/bin
ENV GOPATH=/go
ENV PATH=$PATH:$GOPATH/bin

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
    && rm -rf /var/lib/apt/lists/*

# ==============================================================================
# METABASE
# ==============================================================================
RUN mkdir -p /app/json-scada/metabase/ \
    && wget --inet4-only https://downloads.metabase.com/v0.63.17.x/metabase.jar -O /app/json-scada/metabase/metabase.jar \
    && chmod +x /app/json-scada/metabase/metabase.jar 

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
    && mkdir -p /var/log/postgresql \
    && mkdir -p /var/log/telegraf

# ==============================================================================
# COPY PROJECT SOURCE AND DATA (Build context must be project root)
# ==============================================================================
# Copy the entire project into /app/json-scada
# We assume the context is the project root (one level up from demo-docker)
COPY ./src/ /app/json-scada/src/
COPY ./svg/ /app/json-scada/svg/
COPY ./.agents/skills/ /app/json-scada/.agents/skills/
RUN chmod o+w -R /app/json-scada/svg

# src/svgedit is a git submodule: a checkout made without --recursive leaves it
# empty and its build below would only fail late, so refuse the build here with
# an actionable message instead of shipping an image without the SVG editor.
RUN test -f /app/json-scada/src/svgedit/package.json || ( \
      echo "ERROR: src/svgedit is empty (git submodule not initialized)." >&2; \
      echo "       Run 'git submodule update --init --recursive' and build again." >&2; \
      exit 1 )

# Set environment for builds
ENV DOTNET_CLI_TELEMETRY_OPTOUT=1
ENV NODE_OPTIONS=--max-old-space-size=10000
ENV GO111MODULE=auto
ENV CGO_ENABLED=1

# Create publish directory
RUN mkdir -p /app/json-scada/bin
RUN mkdir -p /app/json-scada/log
RUN ln -s /app /home/jsonscada
RUN useradd nginx
RUN useradd jsonscada

# ==============================================================================
# BUILD .NET PROJECTS
# ==============================================================================
WORKDIR /app/json-scada

## Build lib60870
#RUN cd src/lib60870.netcore/ && dotnet publish --self-contained -p:IsPackable=false -p:GeneratePackageOnBuild=false -p:PublishReadyToRun=true -c Release -o /app/json-scada/bin/
#
## Cleanup lib60870
#RUN cd src/lib60870.netcore/iec101client/ && rm -rf obj bin
#RUN cd src/lib60870.netcore/iec101server/ && rm -rf obj bin
#RUN cd src/lib60870.netcore/iec104client/ && rm -rf obj bin
#RUN cd src/lib60870.netcore/iec104server/ && rm -rf obj bin
#RUN cd src/lib60870.netcore/lib60870.netcore/ && rm -rf obj bin

## Build OPC-UA Client
#RUN cd src/OPC-UA-Client/ && \
#    rm -rf obj bin && dotnet clean && \
#    dotnet publish --self-contained -p:PublishReadyToRun=true -c Release -o /app/json-scada/bin/ && \
#    rm -rf obj bin

## Build libiec61850 (C library)
#RUN cd src/libiec61850 && \
#    rm -rf build && \
#    mkdir -p build && \
#    cd build && \
#    cmake .. && \
#    make && \
#    cp src/libiec61850.so src/libiec61850.so.* /app/json-scada/bin/ || true
#
## Build IEC61850.NET.core
#RUN cd src/libiec61850/dotnet/core/2.0/IEC61850.NET.core.2.0 && \
#    dotnet publish --self-contained -c Release || true
#
## Build IEC 61850 Client
#RUN cd src/iec61850_client && \
#    dotnet publish --self-contained -p:PublishReadyToRun=true -c Release -o /app/json-scada/bin/ && \
#    rm -rf obj bin || true

## Cleanup libiec61850
#RUN cd src/libiec61850/dotnet/core/2.0/IEC61850.NET.core.2.0/ && rm -rf obj bin || true
#RUN cd src/libiec61850 && rm -rf .install || true

# ==============================================================================
# BUILD GO PROJECTS
# ==============================================================================
# Install libpcap for Go builds
RUN apt update && apt install -y libpcap-dev && rm -rf /var/lib/apt/lists/*

# Build calculations
RUN cd src/calculations/ && \
    go mod tidy && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/calculations

# Build cs_data_processor in Go
RUN cd src/cs_data_processor-go/ && \
    go mod tidy && \
    go build -ldflags="-s -w" -o /app/json-scada/bin/cs_data_processor

## Build i104m
#RUN cd src/i104m/ && \
#    go mod tidy && \
#    go build -ldflags="-s -w" && \
#    cp i104m /app/json-scada/bin/

## Build plc4x-client
#RUN cd src/plc4x-client/ && \
#    go mod tidy && \
#    CGO_ENABLED=1 go build -ldflags="-s -w" && \
#    cp plc4x-client /app/json-scada/bin/ || true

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

# Copy ICCP client and server to bin
RUN ARCH=${TARGETARCH:-$(dpkg --print-architecture)} && \
    cd src/iccp/iccp-server && \
    cp iccp-server-linux-${ARCH} /app/json-scada/bin/iccp-server && \
    chmod +x /app/json-scada/bin/iccp-server

RUN ARCH=${TARGETARCH:-$(dpkg --print-architecture)} && \
    cd src/iccp/iccp-client && \
    cp iccp-client-linux-${ARCH} /app/json-scada/bin/iccp-client && \
    chmod +x /app/json-scada/bin/iccp-client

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
    && cd ../cs_custom_processor && npm install && npm run build \
    && cd ../config_server_for_excel && npm install \
    && cd ../grafana_alert2event && npm install \
    && cd ../demo_simul && npm install \
    && cd ../updateUser && npm install \
    && cd ../alarm_beep && npm install \
    && cd ../node-red-driver && npm install && npm run build \
    && cd ../n8n-client && npm install \
    && cd ../carbone-reports && npm install \
    && cd ../backup-mongo && npm install \
    && cd ../mongofw && npm install \
    && cd ../mongowr && npm install \
    && cd ../server_realtime_auth && npm install \
    && cd ../camera-onvif && npm install \
    && cd ../oshmi2json && npm install \
    && cd ../telegraf-listener && npm install \
    && cd ../process_pg_sql && npm install \
    && cd ../OPC-UA-Server && npm install \
    && cd ../mqtt-sparkplug && npm install \
    && cd ../mcp-json-scada-db && npm install && npm run build \
    && cd ../AdminUI && npm install && npm run build && rm -rf node_modules \
    && cd ../svgedit && npm install && npm run build \
    && test -f dist/editor/index.html && rm -rf node_modules \
    && cd ../custom-developments/basic_bargraph \
    && npm install \
    && npx astro telemetry disable \
    && npm run build && test -f dist/index.html && rm -rf node_modules \
    && cd ../advanced_dashboard \
    && npm install \
    && npm run build && test -f dist/index.html && rm -rf node_modules \
    && cd ../transformer_with_command \
    && npm install \
    && npm run build && test -f dist/index.html && rm -rf node_modules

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
# pandapower. amd64 only: pypowsybl publishes no Linux ARM64 wheel, so arm64
# images ship without the driver (its supervisor program stays stopped).
RUN apt update && apt install -y python3-venv && rm -rf /var/lib/apt/lists/* \
    && if [ "${TARGETARCH:-$(dpkg --print-architecture)}" = "amd64" ]; then \
         src/cim-ems/install.sh && test -x src/cim-ems/.venv/bin/python && rm -rf /root/.cache/pip; \
       else echo "CIM-EMS skipped: no pypowsybl wheel for ${TARGETARCH}"; fi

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
COPY ./platform-ubuntu/telegraf-input-opcua.conf /etc/telegraf/telegraf.d/telegraf-input-opcua.conf
COPY ./platform-ubuntu/telegraf-input-mqtt.conf /etc/telegraf/telegraf.d/telegraf-input-mqtt.conf
COPY ./platform-ubuntu/telegraf-input-mongodb.conf /etc/telegraf/telegraf.d/telegraf-input-mongodb.conf
COPY ./platform-ubuntu/telegraf-output-json-scada.conf /etc/telegraf/telegraf.d/telegraf-output-json-scada.conf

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
COPY ./platform-ubuntu/iec104server.ini /etc/supervisor/conf.d/iec104server.ini
COPY ./platform-ubuntu/iec101client.ini /etc/supervisor/conf.d/iec101client.ini
COPY ./platform-ubuntu/iec101server.ini /etc/supervisor/conf.d/iec101server.ini
COPY ./platform-ubuntu/iec61850client.ini /etc/supervisor/conf.d/iec61850client.ini
COPY ./platform-ubuntu/iec61850server.ini /etc/supervisor/conf.d/iec61850server.ini
COPY ./platform-ubuntu/onvif.ini /etc/supervisor/conf.d/onvif.ini
COPY ./platform-ubuntu/metabase.ini /etc/supervisor/conf.d/metabase.ini
COPY ./platform-ubuntu/grafana_server.ini /etc/supervisor/conf.d/grafana_server.ini
COPY ./platform-ubuntu/dnp3_client.ini /etc/supervisor/conf.d/dnp3_client.ini
COPY ./platform-ubuntu/dnp3_server.ini /etc/supervisor/conf.d/dnp3_server.ini
COPY ./platform-ubuntu/mcp_server.ini /etc/supervisor/conf.d/mcp_server.ini
COPY ./platform-ubuntu/modbusclient.ini /etc/supervisor/conf.d/modbusclient.ini
COPY ./platform-ubuntu/sunspecclient.ini /etc/supervisor/conf.d/sunspecclient.ini
COPY ./platform-ubuntu/modbusserver.ini /etc/supervisor/conf.d/modbusserver.ini
COPY ./platform-ubuntu/mongofw.ini /etc/supervisor/conf.d/mongofw.ini
COPY ./platform-ubuntu/mongowr.ini /etc/supervisor/conf.d/mongowr.ini
COPY ./platform-ubuntu/mqtt-sparkplug.ini /etc/supervisor/conf.d/mqtt-sparkplug.ini
COPY ./platform-ubuntu/n8nclient.ini /etc/supervisor/conf.d/n8nclient.ini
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
COPY ./platform-ubuntu/telegraf_listener.ini /etc/supervisor/conf.d/telegraf_listener.ini
COPY ./platform-ubuntu/telegraf.ini /etc/supervisor/conf.d/telegraf.ini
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
# Node-RED settings and user directory for the nodered_runtime program. userDir
# holds flows/credentials, so it lives under conf/ (a volume) and must be
# writable by the service user - the chown of conf/ further below covers it.
COPY ./conf-templates/node-red-settings.js /app/json-scada/conf/node-red-settings.js
RUN mkdir -p /app/json-scada/conf/node-red
COPY ./sql/ /app/json-scada/sql/

# The sql dir must be writable by the jsonscada service user: cs_data_processor
# writes pg_*.sql files there and src/process_pg_sql removes them after loading.
# This must run after the COPY above, which resets ownership/perms to root:root.
RUN chown -R jsonscada /app/json-scada/sql \
    && chmod u+rwx /app/json-scada/sql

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
until psql -h localhost -U "$POSTGRES_USER" -w -d template1 -c "select 1" > /dev/null 2>&1; do\n\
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
COPY supervisord.conf /etc/supervisor/supervisord.conf
    
# Add swappiness to /etc/sysctl.conf for mongodb
RUN echo "vm.swappiness=1" >> /etc/sysctl.conf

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

# ==============================================================================
# VOLUMES
# ==============================================================================
VOLUME ["/var/lib/mongodb", "/var/lib/postgresql", "/var/lib/grafana", "/app/json-scada/svg", "/app/json-scada/conf", "/etc"]

# ==============================================================================
# HEALTHCHECK
# ==============================================================================
HEALTHCHECK --interval=30s --timeout=10s --start-period=60s --retries=3 \
    CMD curl -f http://localhost:8080 || exit 1

# ==============================================================================
# ENTRYPOINT
# ==============================================================================
WORKDIR /app

CMD ["/usr/bin/supervisord", "-c", "/etc/supervisor/supervisord.conf"]
