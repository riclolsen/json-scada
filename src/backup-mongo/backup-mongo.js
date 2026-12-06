/*
 * Command line tool to create backup scripts for later restore.
 *
 * {json:scada} - Copyright (c) 2020-2024 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

'use strict'

const Log = require('./simple-logger.js')
const MongoClient = require('mongodb').MongoClient
const { EJSON } = require('mongodb').BSON
const { LoadConfig } = require('./load-config')
const fs = require('fs')
const OutputDir = 'output'

String.prototype.escapeSpecialChars = function () {
  return this.replace(/\\n/g, '\\n')
    .replace(/\\'/g, "\\'")
    .replace(/\\"/g, '\\"')
    .replace(/\\&/g, '\\&')
    .replace(/\\r/g, '\\r')
    .replace(/\\t/g, '\\t')
    .replace(/\\b/g, '\\b')
    .replace(/\\f/g, '\\f')
}
;(async () => {
  const args = process.argv.slice(2)

  if (args.length > 1) {
    Log.log(
      'This tool can be used to create JSON-SCADA backup scripts (javascript files for mongo/mongosh tool).'
    )
    Log.log(
      'Usage: ' +
        process.argv[0] +
        ' ' +
        process.argv[1] +
        ' [config file name]'
    )
    return
  }

  let configFileArg = null
  if (args.length >= 1) configFileArg = args[0]

  if (!fs.existsSync(OutputDir)) fs.mkdirSync(OutputDir)

  const jsConfig = LoadConfig(configFileArg) // load and parse config file

  // connect to mongodb
  MongoClient.connect(
    jsConfig.mongoConnectionString,
    jsConfig.MongoConnectionOptions
  ).then(async (client) => {
    // connected

    Log.log('Connected to MongoDB.')

    const db = client.db(jsConfig.mongoDatabaseName)

    let usersCollection = db.collection(jsConfig.UsersCollectionName)
    let res = await usersCollection.find({}).toArray()
    if (res) {
      let fd = fs.openSync(
        OutputDir + '/' + jsConfig.UsersCollectionName + '_insert.js',
        'w'
      )
      Log.log('Collection ' + jsConfig.UsersCollectionName)
      res.forEach((element) => {
        Log.log(element.username)
        fs.writeSync(fd, 'db.' + jsConfig.UsersCollectionName + '.insertOne(')
        fs.writeSync(fd, JSON.stringify(element))
        fs.writeSync(fd, ');\n')
      })
      fs.close(fd)
    }

    let rtDataCollection = db.collection(jsConfig.RealtimeDataCollectionName)
    res = await rtDataCollection.find({}).toArray()
    if (res) {
      let fd = fs.openSync(
        OutputDir + '/' + jsConfig.RealtimeDataCollectionName + '_insert.js',
        'w'
      )
      Log.log('Collection ' + jsConfig.RealtimeDataCollectionName)
      res.forEach((element) => {
        Log.log(element.tag)
        fs.writeSync(
          fd,
          'db.' + jsConfig.RealtimeDataCollectionName + '.insertOne('
        )
        fs.writeSync(fd, JSON.stringify(element))
        fs.writeSync(fd, ');\n')
      })
      fs.close(fd)
    }

    res = await rtDataCollection.find({}).toArray()
    if (res) {
      let fd = fs.openSync(
        OutputDir + '/' + jsConfig.RealtimeDataCollectionName + '_update.js',
        'w'
      )
      Log.log('Collection ' + jsConfig.RealtimeDataCollectionName)
      res.forEach((element) => {
        Log.log(element.tag)
        // only fields present on the point are restored; absent ones are left untouched
        const fields = [
          'hiLimit',
          'hihiLimit',
          'hihihiLimit',
          'loLimit',
          'loloLimit',
          'lololoLimit',
          'hysteresis',
          'substituted',
          'alarmDisabled',
          'annotation',
          'notes',
          'commandBlocked',
        ]
        const sets = []
        for (const name of fields) {
          const v = element?.[name]
          if (v === undefined || v === null) continue
          sets.push(
            name +
              ':' +
              (typeof v === 'string' ? JSON.stringify(v) : String(v))
          )
        }
        if (sets.length === 0) return
        fs.writeSync(
          fd,
          'db.' +
            jsConfig.RealtimeDataCollectionName +
            '.updateOne({tag:' +
            JSON.stringify(element.tag) +
            '},{$set:{' +
            sets.join(',') +
            '}});\n'
        )
      })
      fs.close(fd)
    }

    let connectionsCollection = db.collection(
      jsConfig.ProtocolConnectionsCollectionName
    )
    res = await connectionsCollection.find({}).toArray()
    if (res) {
      let fd = fs.openSync(
        OutputDir +
          '/' +
          jsConfig.ProtocolConnectionsCollectionName +
          '_insert.js',
        'w'
      )
      Log.log('Collection ' + jsConfig.ProtocolConnectionsCollectionName)
      res.forEach((element) => {
        Log.log(element.name)
        fs.writeSync(
          fd,
          'db.' + jsConfig.ProtocolConnectionsCollectionName + '.insertOne('
        )
        fs.writeSync(fd, JSON.stringify(element))
        fs.writeSync(fd, ');\n')
      })
      fs.close(fd)
    }

    // IEC61131 soft-PLC projects and their deploy history (src/iec61131-go);
    // _id is left out (the restored documents get new ones); Extended JSON keeps
    // the dates and numeric types the driver reads
    for (const coll of ['iec61131Projects', 'iec61131ProjectHistory']) {
      res = await db.collection(coll).find({}).toArray()
      if (!res || res.length === 0) continue
      const fd = fs.openSync(OutputDir + '/' + coll + '_insert.js', 'w')
      Log.log('Collection ' + coll)
      res.forEach((element) => {
        const { _id, ...doc } = element
        fs.writeSync(
          fd,
          'db.' + coll + '.insertOne(EJSON.parse(' +
            JSON.stringify(EJSON.stringify(doc, { relaxed: false })) +
            '));\n'
        )
      })
      fs.close(fd)
    }

    process.exit()
  })
})()
