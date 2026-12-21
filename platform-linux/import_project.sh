#!/bin/bash

# to be completed and tested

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

cd $TMPPATH

mongosh --quiet --eval "db.realtimeData.deleteMany({})" "$mongoConnectionString"
mongosh --quiet --eval "db.processInstances.deleteMany({})" "$mongoConnectionString"
mongosh --quiet --eval "db.protocolConnections.deleteMany({})" "$mongoConnectionString"
mongosh --quiet --eval "db.protocolDriverInstances.deleteMany({})" "$mongoConnectionString"
mongosh --quiet --eval "db.users.deleteMany({})" "$mongoConnectionString"
mongosh --quiet --eval "db.roles.deleteMany({})" "$mongoConnectionString"

rc=0
# import COLLECTION FILE: a failure sets the exit code of the script
import() {
  mongoimport --uri "$mongoConnectionString" --db $database --collection $1 $FLAGS --file $2 || rc=1
}
# The running processes recreate their own records (process instances, system
# tags) right after the collections are emptied. Delete the records of the
# project by their unique keys immediately before importing them, so that the
# import does not fail with duplicate keys.
# reimport COLLECTION FILE KEY[,KEY]
reimport() {
  mongoimport --uri "$mongoConnectionString" --db $database --collection $1 --mode=delete --upsertFields=$3 --file $2 || rc=1
  import $1 $2
}

import roles roles.json
import users users.json
reimport processInstances processInstances.json processName,processInstanceNumber
import protocolDriverInstances protocolDriverInstances.json
import protocolConnections protocolConnections.json
reimport realtimeData realtimeData.json tag
# optional historical data
# mongoimport --uri "$mongoConnectionString" --db $database --collection hist --file hist.json $FLAGS
# mongoimport --uri "$mongoConnectionString" --db $database --collection backfillData --file backfillData.json $FLAGS
# mongoimport --uri "$mongoConnectionString" --db $database --collection soeData --file soeData.json $FLAGS
# mongoimport --uri "$mongoConnectionString" --db $database --collection userActions --file userActions.json $FLAGS

# displays and screen list (a project may have no screen_list.js)
cp $TMPPATH/*.svg $SVGPATH/ || rc=1
if [ -f $TMPPATH/screen_list.js ]; then
  cp $TMPPATH/screen_list.js $SVGPATH/ || rc=1
fi
exit $rc
