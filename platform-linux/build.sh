#!/bin/bash

# Required tools:
# Dotnet SDK 8.0+
# Golang 1.21+
# Node.js 22.23.4+

ARG1=${1:-linux-x64}
case $(uname -m) in
    x86_64) ARG1="linux-x64" ;;
    aarch64|arm64)    ARG1="linux-arm64";;
esac

ARCHITECTURE="amd64"
case $(uname -m) in
    x86_64) ARCHITECTURE="amd64" ;;
    aarch64|arm64)    ARCHITECTURE="arm64";;
esac

cd ..
mkdir -p bin bin_alt bin-wine
export GOBIN=$PWD/bin
cd src
export DOTNET_CLI_TELEMETRY_OPTOUT=1

#cp src/dnp3/Dnp3Client/Dependencies/OpenSSL/*.dll bin-wine/ 
#cd src/dnp3/Dnp3Client
#dotnet publish --self-contained --runtime win-x64 -p:PublishReadyToRun=true -c Release -o ../../../bin-wine/ Dnp3Client.csproj

# IEC 61850 main drivers are now built in Go (src/iec61850), see the Go section below.
# cd src/libiec61850
# mkdir build
# cd build
# cmake ..
# make
# cp src/libiec61850.so src/libiec61850.so.* ../../../bin_alt/
# cd ../dotnet/core/2.0/IEC61850.NET.core.2.0
# dotnet publish --self-contained --runtime $ARG1 -c Release
# cd ../../../../../iec61850_client
# dotnet publish --self-contained --runtime $ARG1 -p:PublishReadyToRun=true -c Release -o ../../bin_alt/

# cd ../iec61850_server
# dotnet publish --self-contained --runtime $ARG1 -p:PublishReadyToRun=true -c Release -o ../../bin_alt/

# IEC 60870-5-101/104 main drivers are now built in Go (src/iec60870-5), see the Go section below.
# cd ../lib60870.netcore
# dotnet restore
# dotnet publish --self-contained --runtime $ARG1 -p:IsPackable=false -p:GeneratePackageOnBuild=false -p:PublishReadyToRun=true -c Release -o ../../bin_alt/

# cd ../OPC-UA-Client
# dotnet restore
# dotnet publish --self-contained --runtime $ARG1 -p:PublishReadyToRun=true -c Release -o ../../bin/

#cd ../opcdaaehda-client-solution-net
#dotnet build -f net8.0-windows DaAeHdaNetStandard.sln

#cd ../OPC-DA-Client
#dotnet restore
#dotnet publish --self-contained --runtime win-x64 -p:PublishReadyToRun=true -f net8.0-windows -c Release -o ../../bin-wine/ OPC-DA-Client.csproj

go env -w GO111MODULE=auto

cd calculations
go mod tidy 
go build
cp calculations ../../bin/

# cd ../i104m
# go mod tidy 
# go build
# cp i104m ../../bin/

# you may need a lot of memory to build this step, the build may be killed by the system, if necessary add swap, e.g. 8GB RAM + 4GB Swap
# cd ../plc4x-client
# go mod tidy
# go build
# cp plc4x-client ../../bin/

cd ../OPC-UA-Client-Go
go mod tidy
go build -ldflags="-s -w" -o ../../bin/opcua-client

# Go implementation of the DNP3 client and server drivers, drop-in replacements
# for the C++ Dnp3ClientCpp and Dnp3Server. No opendnp3, mongo-cxx-driver or
# OpenSSL build is needed for these.
cd ../dnp3-go
go mod tidy
go build -ldflags="-s -w" -o ../../bin/dnp3-client ./cmd/dnp3client
go build -ldflags="-s -w" -o ../../bin/dnp3-server ./cmd/dnp3server

# Go implementation of the Modbus client and server drivers, replacing the
# former Node.js drivers in src/modbus (services modbusclient/modbusserver).
cd ../modbus-go
go mod tidy
go build -ldflags="-s -w" -o ../../bin/modbus-client ./cmd/modbusclient
go build -ldflags="-s -w" -o ../../bin/sunspec-client ./cmd/sunspecclient
go build -ldflags="-s -w" -o ../../bin/modbus-server ./cmd/modbusserver

# BACnet/IP client driver (service bacnetclient).
cd ../bacnet-go
go mod tidy
go build -ldflags="-s -w" -o ../../bin/bacnet-client ./cmd/bacnetclient

# Beckhoff ADS client driver (service adsclient).
cd ../ads-go
go mod tidy
go build -ldflags="-s -w" -o ../../bin/ads-client ./cmd/adsclient

# Siemens S7 client driver (service s7client).
cd ../s7-go
go mod tidy
go build -ldflags="-s -w" -o ../../bin/s7-client ./cmd/s7client

# TELEGRAF driver (service telegraf_manager). It runs the telegraf of the system.
cd ../telegraf-go
go mod tidy
go build -ldflags="-s -w" -o ../../bin/telegraf-manager ./cmd/telegrafmanager

# MQTT driver (service mqttclient).
cd ../mqtt-go
go mod tidy
go build -ldflags="-s -w" -o ../../bin/mqtt-client ./cmd/mqttclient

# Sparkplug B driver (service sparkplugbclient).
cd ../sparkplugb-go
go mod tidy
go build -ldflags="-s -w" -o ../../bin/sparkplugb-client ./cmd/sparkplugbclient

# FTP/FTPS/SFTP file transfer client driver (service ftpsftpclient).
cd ../ftp-sftp-go
go mod tidy
go build -ldflags="-s -w" -o ../../bin/ftp-sftp-client ./cmd/ftpsftpclient

# IEC 61131-3 soft-PLC driver (service iec61131runtime).
cd ../iec61131-go
go mod tidy
go build -ldflags="-s -w" -o ../../bin/iec61131-runtime ./cmd/iec61131runtime

# Alarm analytics: chatter control (service alarm_analytics).
cd ../alarm-analytics
go mod tidy
go build -ldflags="-s -w" -o ../../bin/alarm-analytics ./cmd/alarm-analytics

cd ../iec60870-5
go mod tidy
go build -o ../../bin/iec104client ./cmd/iec104client
go build -o ../../bin/iec104server ./cmd/iec104server
go build -o ../../bin/iec101client ./cmd/iec101client
go build -o ../../bin/iec101server ./cmd/iec101server
go build -o ../../bin/iec103client ./cmd/iec103client

cd ../iec61850/iec61850_client
go mod tidy
go build -ldflags="-s -w" -o ../../../bin/iec61850_client 

cd ../iec61850_server
go mod tidy
go build -ldflags="-s -w" -o ../../../bin/iec61850_server 
cd ..

# PLC4J client (Java alternative for the PLC4X driver) - built only when JDK 17+ and Maven are available
if command -v mvn >/dev/null 2>&1; then
  cd ../plc4j-client
  mvn -B -ntp -DskipTests package
  cp target/plc4j-client.jar ../../bin/
  cp plc4j-client.sh ../../bin/
  chmod +x ../../bin/plc4j-client.sh
fi

cd ../iccp/iccp-server
#go mod tidy 
#go build
cp iccp-server-linux-$ARCHITECTURE ../../../bin/iccp-server
chmod +x ../../../bin/iccp-server
cd ..

cd ../iccp/iccp-client
#go mod tidy 
#go build
cp iccp-client-linux-$ARCHITECTURE ../../../bin/iccp-client
chmod +x ../../../bin/iccp-client
cd ..

# Grafana MCP server (proxied by mcp-json-scada-db as its grafana_* tools):
# release binary, checksum verified; the build goes on without it on failure
MCP_GRAFANA_VERSION=2.10.0
case $ARCHITECTURE in amd64) GARCH=x86_64 ;; *) GARCH=arm64 ;; esac
JS_BIN=$(cd ../../bin && pwd)
MCPG_TMP=$(mktemp -d)
if (cd "$MCPG_TMP" \
    && BASE=https://github.com/grafana/mcp-grafana/releases/download/v$MCP_GRAFANA_VERSION \
    && TGZ=mcp-grafana_Linux_$GARCH.tar.gz \
    && curl -fsSLO "$BASE/$TGZ" \
    && curl -fsSLO "$BASE/mcp-grafana_${MCP_GRAFANA_VERSION}_checksums.txt" \
    && grep " $TGZ\$" "mcp-grafana_${MCP_GRAFANA_VERSION}_checksums.txt" | sha256sum -c - \
    && tar xzf "$TGZ" mcp-grafana \
    && install -m 0755 mcp-grafana "$JS_BIN/mcp-grafana"); then
  echo "mcp-grafana $MCP_GRAFANA_VERSION installed"
else
  echo "WARNING: mcp-grafana not installed (download or checksum failed); the MCP server runs without the Grafana tools"
fi
rm -rf "$MCPG_TMP"

# release some disk space (only the Go build cache: the service user may be somebody's own account)
go clean -cache

cd ../config_server_for_excel
npm install
cd ../cs_data_processor
npm install

# Go implementation of cs_data_processor, a drop-in replacement for the
# Node.js one (run only one of them per instance number)
cd ../cs_data_processor-go
go mod tidy
go build -ldflags="-s -w" -o ../../bin/cs_data_processor-go

cd ../cs_custom_processor
npm install
npm run build
cd ../mcp-json-scada-db
npm install
npm run build
cd ../grafana_alert2event
npm install
cd ../demo_simul
npm install
cd ../server_realtime_auth
npm install
cd ../updateUser
npm install
cd ../oshmi2json
npm install
cd ../oshmi_sync
npm install
cd ../alarm_beep
npm install
cd ../process_pg_sql
npm install
cd ../mqtt-sparkplug
npm install
cd ../OPC-UA-Server
npm install
cd ../node-red-driver
npm install
npm run build
cd ../n8n-client
npm install
cd ../uns-publisher
npm install
cd ../carbone-reports
npm install
cd ../backup-mongo
npm install
cd ../mongofw
npm install
cd ../mongowr
npm install
cd ../camera-onvif
npm install

cd ../AdminUI
npm install
npm run build

cd ../svgedit
npm install
npm run build

cd ../log-io/ui
npm install
npm run build
cd ../server
npm install
npm run build
cd ../inputs/file
npm install
npm run build

# CIM-EMS driver (Python): virtual environment in src/cim-ems/.venv, x86_64 only (skipped elsewhere)
(cd ../../../cim-ems && ./install.sh)

export NODE_OPTIONS=--max-old-space-size=10000
export ASTRO_TELEMETRY_DISABLED=1

cd ../../../custom-developments/advanced_dashboard
npm install
npx astro telemetry disable
npm run build

cd ../../custom-developments/substation-3d-kor1
npm install
npm run build

cd ../../custom-developments/level-control-3d
npm install
npm run build

cd ../../custom-developments/transformer_with_command
npm install
npm run build

cd ../../../..

