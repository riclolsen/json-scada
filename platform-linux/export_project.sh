#!/bin/sh
set -e
umask 077

# installation root: JS_INSTALL_DIR, else the parent of this script's folder
# (/app/json-scada in the Docker image, ~/json-scada on native installs)
JSPATH=${JS_INSTALL_DIR:-$(cd "$(dirname "$0")/.." && pwd)}
TMPPATH=$JSPATH/tmp
SVGPATH=$JSPATH/svg
CONFFILE=${JS_CONFIG_FILE:-$JSPATH/conf/json-scada.json}
# read JSON config file (node is always installed, jq is not)
mongoConnectionString=$(node -e 'console.log(require(process.argv[1]).mongoConnectionString)' "$CONFFILE")
database=$(node -e 'console.log(require(process.argv[1]).mongoDatabaseName)' "$CONFFILE")

mkdir -p $TMPPATH
rm -rf $TMPPATH/*.*

project_name=${1:-jsproject.zip}

mongoexport --uri "$mongoConnectionString" --db $database --collection realtimeData --out $TMPPATH/realtimeData.json
mongoexport --uri "$mongoConnectionString" --db $database --collection processInstances --out $TMPPATH/processInstances.json
mongoexport --uri "$mongoConnectionString" --db $database --collection protocolDriverInstances --out $TMPPATH/protocolDriverInstances.json
mongoexport --uri "$mongoConnectionString" --db $database --collection protocolConnections --out $TMPPATH/protocolConnections.json
mongoexport --uri "$mongoConnectionString" --db $database --collection users --out $TMPPATH/users.json
mongoexport --uri "$mongoConnectionString" --db $database --collection roles --out $TMPPATH/roles.json
# optional historical data
# mongoexport --uri "$mongoConnectionString" --db $database --collection hist --out $TMPPATH\hist.json
# mongoexport --uri "$mongoConnectionString" --db $database --collection backfillData --out $TMPPATH\backfillData.json
# mongoexport --uri "$mongoConnectionString" --db $database --collection soeData --out $TMPPATH\soeData.json
# mongoexport --uri "$mongoConnectionString" --db $database --collection userActions --out $TMPPATH\userActions.json

for f in "$SVGPATH"/*.svg "$SVGPATH/screen_list.js"; do
  if [ -f "$f" ] && [ ! -L "$f" ]; then cp "$f" "$TMPPATH/"; fi
done

# Do not pass unmatched wildcards to the Python fallback.
cd "$TMPPATH"
set -- ./*.json
for f in ./screen_list.js ./*.svg; do
  if [ -f "$f" ]; then set -- "$@" "$f"; fi
done
if command -v zip >/dev/null 2>&1; then
  zip -j "$TMPPATH/$project_name" "$@"
else
  python3 -m zipfile -c "$TMPPATH/$project_name" "$@"
fi
