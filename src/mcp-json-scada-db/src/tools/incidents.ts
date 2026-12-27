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
// Alarm incidents: the alarms of one event together, with the probable cause,
// as the alarm-analytics service keeps them (docs/schema.md, alarmIncidents).
// Read from MongoDB.

import { ObjectId } from 'mongodb'
import { z } from 'zod'
import type { McpServer } from '@modelcontextprotocol/server'
import type { ConnectionManager } from '../jsonscada/connection-manager.js'
import { errorResult, jsonResult, notConnectedResult } from './util.js'

const HOUR_MS = 60 * 60 * 1000
const MAX_ALARMS = 500

export function registerIncidentTools(server: McpServer, mgr: ConnectionManager) {
  server.registerTool(
    'get_incidents',
    {
      title: 'Get Alarm Incidents',
      annotations: { readOnlyHint: true, openWorldHint: false },
      description:
        'Alarm incidents: the alarms of one event (such as a trip) together, with the probable causes ranked and ' +
        'their reasons. Answers those that began in the last hours, newest first; with incidentId, one incident and ' +
        'its alarms by event time. A cause is an estimate: tell its confidence, and check it against the alarms and ' +
        'the SOE. mayHoldOthers = there were many alarms at the time and unrelated ones can be in it. kind ' +
        'reconnection = changes found when a connection returned, whose order says nothing about a cause. Reasons: ' +
        'protectionOperated, breakerChange, protectionStarted, limitAlarm, stateChange; first (n = ms before the ' +
        'next, 0 = tie), after (n = ms after the first), above (feeds or contains the equipment of n of `of` alarms).',
      inputSchema: z.object({
        incidentId: z.string().regex(/^[0-9a-f]{24}$/i).optional(),
        hours: z.number().min(0.1).max(24 * 90).default(24),
        group1: z.string().max(200).optional().describe('Only incidents with alarms of this station'),
        limit: z.number().int().min(1).max(100).default(20),
      }),
    },
    async ({ incidentId, hours, group1, limit }) => {
      if (!mgr.status.HintMongoIsConnected) return notConnectedResult()
      try {
        const incidents = mgr.getCollection('alarmIncidents')
        const alarms = mgr.getCollection('alarmsData')
        const filter = incidentId
          ? { _id: new ObjectId(incidentId) }
          : {
              status: { $ne: 'merged' },
              timeBegin: { $gte: new Date(Date.now() - hours * HOUR_MS) },
              ...(group1 ? { group1List: group1 } : {}),
            }
        const docs = await incidents.find(filter as any).sort({ timeBegin: -1 }).limit(limit + 1).toArray() as any[]
        if (incidentId && !docs.length) return jsonResult({ incidents: [], hint: 'No incident with this id' })
        const more = docs.length > limit
        const result = await Promise.all(docs.slice(0, limit).map(async (d) => {
          const members = { _id: { $in: d.alarmIds ?? [] } }
          const [active, unacknowledged] = await Promise.all([
            alarms.countDocuments({ ...members, active: true } as any),
            alarms.countDocuments({ ...members, ack: 0 } as any),
          ])
          return {
            incidentId: String(d._id), status: d.status, kind: d.kind, title: d.title,
            ...(d.connection ? { connection: d.connection } : {}),
            stations: d.group1List, timeBegin: d.timeBegin, timeLast: d.timeLast, alarmCount: Number(d.alarmCount),
            active, unacknowledged, highestPriority: Number(d.highestPriority), mayHoldOthers: d.mayHoldOthers === true,
            causes: d.kind === 'reconnection' ? [] : (d.causes ?? []).map((c: any) => ({
              tag: c.tag, description: c.description, confidence: c.confidence, reasons: c.reasons,
            })),
          }
        }))
        if (!incidentId) return jsonResult({ incidents: result, more })
        const at = (a: any) => (a.timeTagAtSourceOk && a.timeTagAtSource ? a.timeTagAtSource : a.timeTag)
        const rows = (await alarms.find({ _id: { $in: docs[0].alarmIds ?? [] } } as any).toArray() as any[])
          .sort((a, b) => Number(at(a)) - Number(at(b)))
        return jsonResult({
          incidents: result,
          alarms: rows.slice(0, MAX_ALARMS).map((a) => ({
            time: at(a), timeIsFromSource: !!(a.timeTagAtSourceOk && a.timeTagAtSource), tag: a.tag,
            description: a.description, group1: a.group1, priority: Number(a.priority), alarmText: a.alarmText,
            active: a.active, acknowledged: Number(a.ack) !== 0,
          })),
          alarmsNotListed: Math.max(0, rows.length - MAX_ALARMS),
        })
      } catch (e) {
        return errorResult('Error reading the incidents', e)
      }
    }
  )
}
