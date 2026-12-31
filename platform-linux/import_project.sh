#!/bin/sh

# installation root: JS_INSTALL_DIR, else the parent of this script's folder
# (/app/json-scada in the Docker image, ~/json-scada on native installs)
JSPATH=${JS_INSTALL_DIR:-$(cd "$(dirname "$0")/.." && pwd)}
TMPPATH=$JSPATH/tmp
SVGPATH=$JSPATH/svg
CONFFILE=${JS_CONFIG_FILE:-$JSPATH/conf/json-scada.json}
# read JSON config file (node is always installed, jq is not)
mongoConnectionString=$(node -e 'console.log(require(process.argv[1]).mongoConnectionString)' "$CONFFILE")
database=$(node -e 'console.log(require(process.argv[1]).mongoDatabaseName)' "$CONFFILE")
FLAGS=--mode=upsert

cd $TMPPATH || exit 1

# nothing is deleted unless every file to import is there (an empty file is
# fine: mongoexport writes one for an empty collection)
for f in roles users processInstances protocolDriverInstances protocolConnections realtimeData; do
  if [ ! -f $f.json ]; then
    echo "Project file not found: $TMPPATH/$f.json, nothing was changed!"
    exit 1
  fi
done

# The tags are imported in small files (see reimport below), the system tags
# (the ones the running processes recreate) apart from the others.
CHUNKS=$TMPPATH/import_chunks
rm -rf "$CHUNKS"
mkdir "$CHUNKS" || exit 1
trap 'rm -rf "$CHUNKS"' EXIT
SYSTAG='"tag":"_System\.'
LC_ALL=C grep "$SYSTAG" realtimeData.json > "$CHUNKS/system"
[ $? -le 1 ] || exit 1
LC_ALL=C grep -v "$SYSTAG" realtimeData.json > "$CHUNKS/others"
[ $? -le 1 ] || exit 1
split -a 4 -l 20 "$CHUNKS/system" "$CHUNKS/tags.0." || exit 1
split -a 4 -l 500 "$CHUNKS/others" "$CHUNKS/tags.1." || exit 1

mongosh --quiet --eval "db.realtimeData.deleteMany({})" "$mongoConnectionString" || exit 1
mongosh --quiet --eval "db.processInstances.deleteMany({})" "$mongoConnectionString" || exit 1
mongosh --quiet --eval "db.protocolConnections.deleteMany({})" "$mongoConnectionString" || exit 1
mongosh --quiet --eval "db.protocolDriverInstances.deleteMany({})" "$mongoConnectionString" || exit 1
mongosh --quiet --eval "db.users.deleteMany({})" "$mongoConnectionString" || exit 1
mongosh --quiet --eval "db.roles.deleteMany({})" "$mongoConnectionString" || exit 1

rc=0
# import COLLECTION FILE: a failure sets the exit code of the script
import() {
  mongoimport --uri "$mongoConnectionString" --db $database --collection $1 $FLAGS --file $2 || rc=1
}
# The running processes recreate their own records (process instances, system
# tags) right after the collections are emptied. Delete the records of the
# project by their unique keys immediately before importing them, so that the
# import does not fail with duplicate keys. A process can still recreate a
# record between the delete and the import (drivers create their status tags
# while starting). The upsert import can be repeated safely, so try again
# (delete, import) up to 30 times before giving up; if all fail, the collection
# is left partly imported and the script exits non-zero.
# Keep the files short: a long one takes seconds to import, enough for some
# process to recreate a tag every time.
# reimport COLLECTION FILE KEY[,KEY]
reimport() {
  n=0
  while [ $n -lt 30 ]; do
    n=$((n + 1))
    mongoimport --uri "$mongoConnectionString" --db $database --collection $1 --mode=delete --upsertFields=$3 --file $2
    mongoimport --uri "$mongoConnectionString" --db $database --collection $1 $FLAGS --file $2 && return 0
  done
  rc=1
}

import roles roles.json
import users users.json
reimport processInstances processInstances.json processName,processInstanceNumber
import protocolDriverInstances protocolDriverInstances.json
import protocolConnections protocolConnections.json
for f in "$CHUNKS"/tags.*; do
  if [ -s "$f" ]; then reimport realtimeData "$f" tag; fi
done
# optional historical data
# mongoimport --uri "$mongoConnectionString" --db $database --collection hist --file hist.json $FLAGS
# mongoimport --uri "$mongoConnectionString" --db $database --collection backfillData --file backfillData.json $FLAGS
# mongoimport --uri "$mongoConnectionString" --db $database --collection soeData --file soeData.json $FLAGS
# mongoimport --uri "$mongoConnectionString" --db $database --collection userActions --file userActions.json $FLAGS

# displays and screen list (a project may have no screen_list.js)
for f in "$TMPPATH"/*.svg; do
  if [ -f "$f" ]; then cp --remove-destination "$f" "$SVGPATH/" || rc=1; fi
done
if [ -f $TMPPATH/screen_list.js ]; then
  cp --remove-destination "$TMPPATH/screen_list.js" "$SVGPATH/" || rc=1
fi
exit $rc
