/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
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

module.exports = {
  NAME: 'MQTT-UNS',
  ENV_PREFIX: 'JS_MQTTUNS_',
  MSG: '{json:scada} - MQTT Unified Namespace Publisher',
  VERSION: '0.1.0',
  MQTT_KEEPALIVE: 15, // s
  MQTT_CONNECT_TIMEOUT: 30, // s
  MQTT_RECONNECT_PERIOD: 5, // s
  PG_RETRY_MS: 5000, // wait after a PostgreSQL failure
  PG_STATEMENT_TIMEOUT_MS: 30000,
  INFO_INTERVAL_MS: 30000, // period of the retained "info" message
  STATS_INTERVAL_MS: 30000, // period of the MongoDB connection stats
  // fraction of a model's assets above which its whole view is read
  FULL_READ_FRACTION: 0.2,
  // polling pauses while this many MQTT messages wait to be sent or acknowledged
  MAX_OUTSTANDING: 20000,
}
