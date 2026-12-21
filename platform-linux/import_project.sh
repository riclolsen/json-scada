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

mongoimport --uri "$mongoConnectionString" --db $database --collection roles  $FLAGS --file roles.json
mongoimport --uri "$mongoConnectionString" --db $database --collection users $FLAGS --file users.json 
mongoimport --uri "$mongoConnectionString" --db $database --collection processInstances $FLAGS --file processInstances.json
mongoimport --uri "$mongoConnectionString" --db $database --collection protocolDriverInstances $FLAGS --file protocolDriverInstances.json
mongoimport --uri "$mongoConnectionString" --db $database --collection protocolConnections $FLAGS --file protocolConnections.json
mongoimport --uri "$mongoConnectionString" --db $database --collection realtimeData $FLAGS --file realtimeData.json
# optional historical data
# mongoimport --uri "$mongoConnectionString" --db $database --collection hist --file hist.json $FLAGS
# mongoimport --uri "$mongoConnectionString" --db $database --collection backfillData --file backfillData.json $FLAGS
# mongoimport --uri "$mongoConnectionString" --db $database --collection soeData --file soeData.json $FLAGS
# mongoimport --uri "$mongoConnectionString" --db $database --collection userActions --file userActions.json $FLAGS

cp $TMPPATH/*.svg $SVGPATH/
cp $TMPPATH/screen_list.js $SVGPATH/
