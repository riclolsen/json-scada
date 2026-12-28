#!/bin/bash
#
# {json:scada} - migrate legacy supervisor driver program files into the manager-owned
# directory so protocol driver services can be created / altered / removed from the
# AdminUI (process management). Run once, with sudo, on an existing install.
#
# What it does:
#   - moves protocol-driver *.ini files from the system supervisor include dir
#     (/etc/supervisord.d on RHEL, /etc/supervisor/conf.d on Ubuntu) into
#     <install root>/conf/supervisor.d, owned by the service user;
#   - leaves core service files (mongodb, postgres, nginx, auth server, ...) in place;
#   - reloads supervisor so nothing restarts unexpectedly.
#
# Usage: sudo ./migrate_supervisor_inis.sh [service_user] [json_scada_dir]
# Defaults: the installation this script is in, and the user that owns it.

set -e

JS_DIR="${2:-$(cd "$(dirname "$0")/.." && pwd)}"
JS_USER="${1:-$(stat -c %U "$JS_DIR")}"
MANAGED_DIR="$JS_DIR/conf/supervisor.d"

# Detect the system include directory.
if [ -d /etc/supervisord.d ]; then
  SYS_DIR=/etc/supervisord.d
elif [ -d /etc/supervisor/conf.d ]; then
  SYS_DIR=/etc/supervisor/conf.d
else
  echo "Could not find the supervisor include directory (/etc/supervisord.d or /etc/supervisor/conf.d)."
  exit 1
fi

# File base names of the manageable protocol driver *.ini files. These are FILE
# names, not supervisor program names: shipped files keep names like
# iccp_client.ini while the program inside is [program:iccpclient] (the process
# manager derives program names from the driver catalog keys). Both spellings of
# any file renamed over time are listed so old installs migrate too.
DRIVER_KEYS="iec104client iec104server iec101client iec101server dnp3client dnp3server \
iec61850client iec61850server iccpclient iccpserver iccp_client iccp_server \
mqttsparkplugclient mqtt-sparkplug opcuaclient opcuaserver opcua_client opcua_server \
opcdaclient plctags plc4xclient plc4jclient telegraf-listener telegraf_listener \
i104m onvif modbusclient modbusserver sunspecclient bacnetclient s7client mqttclient sparkplugbclient ftpsftpclient iec61131runtime nodered_driver n8nclient unspublisher alarm_analytics"

echo "Migrating legacy supervisor driver files:"
echo "  from: $SYS_DIR"
echo "  to:   $MANAGED_DIR (owned by $JS_USER)"

mkdir -p "$MANAGED_DIR"
chown "$JS_USER": "$MANAGED_DIR"

moved=0
for key in $DRIVER_KEYS; do
  for f in "$SYS_DIR/$key.ini"; do
    if [ -f "$f" ]; then
      dest="$MANAGED_DIR/$(basename "$f")"
      if [ -f "$dest" ]; then
        echo "  skip (already managed): $(basename "$f")"
        continue
      fi
      mv "$f" "$dest"
      chown "$JS_USER": "$dest"
      echo "  moved: $(basename "$f")"
      moved=$((moved + 1))
    fi
  done
done

echo "Moved $moved file(s). Reloading supervisor..."
supervisorctl reread || true
supervisorctl update || true
echo "Done. Driver services can now be managed from the AdminUI."
