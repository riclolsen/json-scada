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

// Points whose traffic or alarms are suppressed, by the alarm-analytics
// service or by an operator (docs/schema.md, pointSuppressions). Read from
// MongoDB; suppressing and releasing is in operator.ts. Also the points that
// the drivers write most often.

import { z } from 'zod'
import type { McpServer } from '@modelcontextprotocol/server'
import type { ConnectionManager } from '../jsonscada/connection-manager.js'
import { errorResult, jsonResult, notConnectedResult } from './util.js'

const DAY_MS = 24 * 60 * 60 * 1000
// the stats of a driver that stopped say nothing about now
const STATS_STALE_MS = 5 * 60000
const ADDRESS_FIELDS = ['protocolSourceCommonAddress', 'protocolSourceObjectAddress']

export function registerSuppressionTools(server: McpServer, mgr: ConnectionManager) {
  server.registerTool(
    'get_suppressed_points',
    {
      title: 'Get Suppressed Points',
      annotations: { readOnlyHint: true, openWorldHint: false },
      description:
        'Points whose traffic (level 1) or traffic and alarms (level 2, shelved) are suppressed now, because ' +
        'they chatter or because an operator shelved them, and points whose scan an operator stopped (level 3: ' +
        'their driver sends nothing and they are invalid on purpose), with their current value. A shelved point ' +
        'raises no alarm even when inAlarmState is true. includeLog adds the recent actions of the suppression log: ' +
        'observed = the policy only observes and nothing was applied, action report = a protected point that ' +
        'chatters and keeps its full load.',
      inputSchema: z.object({
        group1: z.string().max(200).optional().describe('Only this station'),
        includeLog: z.boolean().default(false),
        logDays: z.number().min(0.01).max(90).default(1),
        limit: z.number().int().min(1).max(500).default(100),
      }),
    },
    async ({ group1, includeLog, logDays, limit }) => {
      if (!mgr.status.HintMongoIsConnected) return notConnectedResult()
      try {
        const filter = group1 ? { group1 } : {}
        const entries = mgr.getCollection('pointSuppressions')
        const [total, docs] = await Promise.all([
          entries.countDocuments(filter),
          entries.find(filter).sort({ since: -1 }).limit(limit).toArray(),
        ])
        const points = await mgr.getRealtimeDataCollection()
          .find({ _id: { $in: docs.map((d) => d['_id']) } } as any, {
            projection: { type: 1, value: 1, valueString: 1, invalid: 1, alarmState: 1, alarmDisabled: 1, timeTag: 1 },
          }).toArray() as any[]
        const byKey = new Map(points.map((p) => [Number(p._id), p]))
        const log = includeLog
          ? await mgr.getCollection('suppressionLog')
              .find({ ...filter, timeTag: { $gte: new Date(Date.now() - logDays * DAY_MS) } }, { projection: { _id: 0 } })
              .sort({ timeTag: -1 }).limit(limit).toArray()
          : undefined
        return jsonResult({
          total,
          points: docs.map((d: any) => {
            const p = byKey.get(Number(d._id))
            return {
              pointKey: Number(d._id), tag: d.tag, description: d.description, group1: d.group1, level: Number(d.level),
              by: d.by, reason: d.reason, policy: d.policy, since: d.since, until: d.until, needsReview: !!d.needsReview,
              value: p?.value, valueString: p?.valueString, invalid: p?.invalid, valueTime: p?.timeTag,
              alarmDisabled: p?.alarmDisabled,
              inAlarmState: p?.type === 'digital' && Number(p.value) === Number(p.alarmState),
            }
          }),
          ...(log ? { log } : {}),
        })
      } catch (e) {
        return errorResult('Error reading the suppressed points', e)
      }
    }
  )

  server.registerTool(
    'get_busiest_points',
    {
      title: 'Get Busiest Points',
      annotations: { readOnlyHint: true, openWorldHint: false },
      description:
        'The points that the protocol drivers wrote most often in the last minute (up to 10 per connection), with ' +
        'writes and changes per minute. Many writes with few changes are values repeated without need: recommend a ' +
        'deadband or a slower scan in the connection or the device. Only drivers with stats.scanRevision report it.',
      inputSchema: z.object({
        connectionNumber: z.number().int().optional().describe('Only this protocol connection'),
        limit: z.number().int().min(1).max(200).default(50),
      }),
    },
    async ({ connectionNumber, limit }) => {
      if (!mgr.status.HintMongoIsConnected) return notConnectedResult()
      try {
        const conns = await mgr.getCollection('protocolConnections')
          .find({
            'stats.busiestPoints.0': { $exists: true },
            'stats.timeTag': { $gte: new Date(Date.now() - STATS_STALE_MS) },
            ...(connectionNumber !== undefined ? { protocolConnectionNumber: connectionNumber } : {}),
          }, { projection: { name: 1, protocolDriver: 1, protocolConnectionNumber: 1, 'stats.busiestPoints': 1 } })
          .toArray() as any[]
        const busy = conns
          .flatMap((c) => c.stats.busiestPoints.map((b: any) => ({ c, b })))
          .sort((x, y) => Number(y.b.writes) - Number(x.b.writes))
          .slice(0, limit)
        const rtData = mgr.getRealtimeDataCollection()
        const points = await Promise.all(busy.map(async ({ c, b }) => {
          // drivers know a point by its key or by its address
          const where = b.pointKey !== undefined
            ? { _id: Number(b.pointKey) }
            : {
                protocolSourceConnectionNumber: Number(c.protocolConnectionNumber),
                ...Object.fromEntries(ADDRESS_FIELDS.filter((k) => b[k] !== undefined).map((k) => [k, b[k]])),
              }
          const tags = await rtData
            .find({ ...where, origin: 'supervised' } as any, { projection: { tag: 1, description: 1, group1: 1 } })
            .limit(10).toArray() as any[]
          return {
            connection: c.name, connectionNumber: Number(c.protocolConnectionNumber), driver: c.protocolDriver,
            writesPerMinute: Number(b.writes), changesPerMinute: Number(b.changes),
            points: tags.map((p) => ({ pointKey: Number(p._id), tag: p.tag, description: p.description, group1: p.group1 })),
          }
        }))
        return jsonResult({ busiest: points })
      } catch (e) {
        return errorResult('Error reading the busiest points', e)
      }
    }
  )
}
