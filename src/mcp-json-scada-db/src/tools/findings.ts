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
// Sensor findings: analog points with more noise than usual, spikes, a wrong
// clock or drift, as the alarm-analytics service keeps them (docs/schema.md,
// sensorFindings). Read from MongoDB.

import { z } from 'zod'
import type { McpServer } from '@modelcontextprotocol/server'
import type { ConnectionManager } from '../jsonscada/connection-manager.js'
import { errorResult, jsonResult, notConnectedResult } from './util.js'

const UNITS: Record<string, string> = { noise: 'unit of the point', spikes: 'spikes a day', clock: 'seconds' }
const FALLBACK_UNIT = 'unit of the point'

export function registerFindingTools(server: McpServer, mgr: ConnectionManager) {
  server.registerTool(
    'get_sensor_findings',
    {
      title: 'Get Sensor Findings',
      annotations: { readOnlyHint: true, openWorldHint: false },
      description:
        'Analog points that got worse than they usually are, found once an hour from the historian: noise (value and ' +
        'usual: typical distance of a value from its neighbours), spikes (single values far from their neighbours, a ' +
        'day) and clock (source time wrong by a constant amount, positive = the device is behind; one finding for a ' +
        'whole device, points = how many), and once a day drift (value and usual: difference to the reference, which is ' +
        'the CIM-EMS state estimator or a residual attribute of an equipment model). A drift tells that the measurement ' +
        'or its reference is wrong, and the state estimator shows only a part of the error. A finding is a reason to check the sensor, not a proof that it is broken. ' +
        'Small noise is mostly not found, a point needs 14 days with values, and sensors that stopped changing ' +
        'are not looked for, nor drift without a reference: an empty list does not prove that every sensor is good. The hourly ' +
        'statistics are in the PostgreSQL tables analytics.signal_stats and analytics.reference_stats.',
      inputSchema: z.object({
        status: z.enum(['active', 'open', 'accepted', 'ignored', 'resolved', 'all']).default('active')
          .describe('active = open and accepted'),
        kind: z.enum(['noise', 'spikes', 'clock', 'drift']).optional(),
        group1: z.string().max(200).optional().describe('Only findings of this station'),
        limit: z.number().int().min(1).max(500).default(100),
      }),
    },
    async ({ status, kind, group1, limit }) => {
      if (!mgr.status.HintMongoIsConnected) return notConnectedResult()
      try {
        const filter = {
          ...(status === 'all' ? {} : { status: status === 'active' ? { $in: ['open', 'accepted'] } : status }),
          ...(kind ? { kind } : {}),
          ...(group1 ? { group1List: group1 } : {}),
        }
        const [docs, service] = await Promise.all([
          mgr.getCollection('sensorFindings').find(filter as any).sort({ since: -1 }).limit(limit + 1).toArray() as Promise<any[]>,
          mgr.getCollection('protocolDriverInstances').findOne({ protocolDriver: 'ALARM-ANALYTICS' } as any) as Promise<any>,
        ])
        return jsonResult({
          // not updated when this is hours old
          checkedUntilHour: service?.stats?.healthHour ?? null,
          pointsChecked: Number(service?.stats?.healthPoints ?? 0),
          ...(service?.stats?.healthError ? { error: service.stats.healthError } : {}),
          ...(service?.stats?.referenceError ? { referenceError: service.stats.referenceError } : {}),
          findings: docs.slice(0, limit).map((d) => ({
            kind: d.kind, tag: d.tag, description: d.description, stations: d.group1List ?? [],
            points: Number(d.points), value: Number(d.value),
            ...(d.kind === 'clock' ? {} : { usual: Number(d.usual) }), valueIn: UNITS[d.kind] ?? (d.reference?.unit || FALLBACK_UNIT),
            ...(d.reference ? { reference: d.reference.name } : {}),
            since: d.since, lastSeen: d.lastSeen, status: d.status,
            ...(d.status === 'ignored' ? { ignoredUntil: d.ignoredUntil ?? 'for ever' } : {}),
            ...(d.resolvedAt ? { resolvedAt: d.resolvedAt } : {}),
            ...(d.by ? { by: d.by, note: d.note } : {}),
          })),
          more: docs.length > limit,
        })
      } catch (e) {
        return errorResult('Error reading the sensor findings', e)
      }
    }
  )
}
