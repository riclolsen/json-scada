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

// Operator actions through the realtime Web API (/Invoke/ WriteRequest), the
// same path the HMI uses, so rights (ackAlarms, ackEvents, enterAnnotations,
// disableAlarms, enterLimits, enterNotes, substituteValues), group1 filters,
// user-action audit and annotation events all apply.

import { z } from 'zod'
import type { McpServer } from '@modelcontextprotocol/server'
import { AdminApiClient } from '../jsonscada/admin-api.js'
import { ConnectionManager } from '../jsonscada/connection-manager.js'
import { errorResult, jsonResult, notConnectedResult, textResult } from './util.js'

// server_realtime_auth opc_codes.js
const WRITE_REQUEST = 671
const ATTR_DESCRIPTION = 5
const ATTR_ALARM_EVENTS_ACK = 100000004
const ACK = {
  AckOneEvent: 0x1,
  RemoveOneEvent: 0x2,
  AckPointEvents: 0x4,
  RemovePointEvents: 0x8,
  AckAllEvents: 0x40,
  RemoveAllEvents: 0x80,
  AckOneAlarm: 0x100,
  AckAllAlarms: 0x400,
  SilenceBeep: 0x1000,
}

const nodeId = (point: { tag?: string; pointKey?: number }) =>
  point.pointKey !== undefined ? { IdType: 0, Id: point.pointKey } : { IdType: 1, Id: point.tag }

// out-of-range alarm limits, from the most severe low to the most severe high
// (alarmRange -3..-1 below lololo/lolo/loLimit, 1..3 above hi/hihi/hihihiLimit)
const LIMIT_FIELDS = ['lololoLimit', 'loloLimit', 'loLimit', 'hiLimit', 'hihiLimit', 'hihihiLimit'] as const

async function findPoint(mgr: ConnectionManager, tag?: string, pointKey?: number) {
  const q: any = pointKey !== undefined ? { _id: pointKey } : { tag }
  return mgr.getRealtimeDataCollection().findOne(q, {
    projection: {
      _id: 1, tag: 1, type: 1, origin: 1, description: 1, value: 1, valueString: 1, alarmed: 1, alarmDisabled: 1,
      annotation: 1, notes: 1, ...Object.fromEntries(LIMIT_FIELDS.map((f) => [f, 1])), hysteresis: 1, substituted: 1, invalid: 1, group1: 1,
    },
  })
}

export function registerOperatorTools(server: McpServer, api: AdminApiClient, mgr: ConnectionManager) {
  server.registerTool(
    'acknowledge_alarms_events',
    {
      title: 'Acknowledge Alarms and Events',
      description:
        'Operator acknowledgement as in the HMI alarm/event viewers. scope "point" acts on one tag: ' +
        'ackAlarm clears its alarmed flag, ackEvents acknowledges its events, removeEvents hides them from the ' +
        'event lists. scope "all" acts on every point/event visible to the MCP user (group1 filter of its ' +
        'role): ackAlarm = acknowledge all alarms, ackEvents = all events, removeEvents = remove all ' +
        'acknowledged/unacknowledged events (a few seconds guard window is kept). silenceBeep stops the ' +
        'audible alarm. Needs the ackAlarms / ackEvents rights of the MCP account. Returns the counts before ' +
        'and after.',
      inputSchema: z.object({
        scope: z.enum(['point', 'all']),
        tag: z.string().optional().describe('Point tag (scope point)'),
        ackAlarm: z.boolean().optional().default(false),
        ackEvents: z.boolean().optional().default(false),
        removeEvents: z.boolean().optional().default(false),
        silenceBeep: z.boolean().optional().default(false),
      }),
      annotations: { readOnlyHint: false, destructiveHint: false },
    },
    async ({ scope, tag, ackAlarm, ackEvents, removeEvents, silenceBeep }) => {
      if (!mgr.status.HintMongoIsConnected) return notConnectedResult()
      try {
        if (!ackAlarm && !ackEvents && !removeEvents && !silenceBeep)
          return textResult('Choose at least one of ackAlarm, ackEvents, removeEvents, silenceBeep.', true)
        if (scope === 'point' && !tag) return textResult('scope "point" needs tag.', true)
        const rtd = mgr.getRealtimeDataCollection()
        const soe = mgr.getSoeDataCollection()
        const counts = async () => {
          const f = scope === 'point' ? { tag } : {}
          const [alarmed, unackedEvents, listedEvents] = await Promise.all([
            rtd.countDocuments({ ...f, alarmed: true } as any),
            soe.countDocuments({ ...f, ack: 0 } as any),
            soe.countDocuments({ ...f, ack: { $lte: 1 } } as any),
          ])
          return { alarmed, unackedEvents, listedEvents }
        }
        if (scope === 'point' && !(await rtd.findOne({ tag } as any, { projection: { _id: 1 } })))
          return textResult(`Point '${tag}' not found.`, true)
        const before = await counts()
        let flags = 0
        if (scope === 'point') {
          if (ackAlarm) flags |= ACK.AckOneAlarm
          if (removeEvents) flags |= ACK.RemovePointEvents
          else if (ackEvents) flags |= ACK.AckPointEvents
        } else {
          if (ackAlarm) flags |= ACK.AckAllAlarms
          if (removeEvents) flags |= ACK.RemoveAllEvents
          else if (ackEvents) flags |= ACK.AckAllEvents
        }
        if (silenceBeep) flags |= ACK.SilenceBeep
        await api.invoke(WRITE_REQUEST, {
          NodesToWrite: [
            {
              NodeId: scope === 'point' ? { IdType: 1, Id: tag } : { IdType: 1, Id: '' },
              AttributeId: ATTR_ALARM_EVENTS_ACK,
              Value: { Type: 6, Body: flags },
            },
          ],
        })
        const after = await counts()
        return jsonResult({ scope, ...(tag ? { tag } : {}), done: { ackAlarm, ackEvents, removeEvents, silenceBeep }, before, after })
      } catch (e) {
        return errorResult('Error acknowledging', e)
      }
    }
  )

  server.registerTool(
    'set_point_properties',
    {
      title: 'Set Point Properties',
      description:
        'Change operator properties of a point as the HMI point dialog does: annotation (a tag-out / blocking ' +
        'note shown on displays, empty string clears it; creates an event), alarmDisabled (inhibit alarms), ' +
        'loLimit / loloLimit / lololoLimit / hiLimit / hihiLimit / hihihiLimit / hysteresis (analog out-of-range ' +
        'alarm levels, alarmRange -1..-3 / 1..3; they must not decrease from lololoLimit to hihihiLimit), notes (free text documentation) and ' +
        'substituteValue (replace the value of a supervised or calculated point, e.g. a failed meter, or enter the ' +
        'value of a manual one; the source updates of a substituted point are ignored until endSubstitution true ' +
        'gives it back its source value). Fields not given keep ' +
        'their current value. Limits need the point to be analog. Each change needs the matching right of the MCP account (enterAnnotations, ' +
        'disableAlarms, enterLimits, enterNotes, substituteValues); changes without the right are silently ' +
        'ignored by the server, so the result re-reads the point and lists what actually changed. For ' +
        'configuration changes (descriptions, scaling, addresses) use update_tag instead.',
      inputSchema: z.object({
        tag: z.string().optional(),
        pointKey: z.number().int().optional(),
        annotation: z.string().max(2000).optional(),
        alarmDisabled: z.boolean().optional(),
        loLimit: z.number().optional(),
        loloLimit: z.number().optional(),
        lololoLimit: z.number().optional(),
        hiLimit: z.number().optional(),
        hihiLimit: z.number().optional(),
        hihihiLimit: z.number().optional(),
        hysteresis: z.number().min(0).optional(),
        notes: z.string().max(5000).optional(),
        substituteValue: z.number().optional(),
        endSubstitution: z.boolean().optional(),
      }),
      annotations: { readOnlyHint: false, destructiveHint: false },
    },
    async (a) => {
      if (!mgr.status.HintMongoIsConnected) return notConnectedResult()
      try {
        if (a.tag === undefined && a.pointKey === undefined) return textResult('Give tag or pointKey.', true)
        const keys = ['annotation', 'alarmDisabled', ...LIMIT_FIELDS, 'hysteresis', 'notes', 'substituteValue', 'endSubstitution'] as const
        if (!keys.some((k) => a[k] !== undefined)) return textResult('Give at least one property to change.', true)
        const prev: any = await findPoint(mgr, a.tag, a.pointKey)
        const num = (v: unknown, d: number) => (typeof v === 'number' && !Number.isNaN(v) ? v : d)
        if (!prev) return textResult(`Point ${a.tag ?? a.pointKey} not found.`, true)
        const limits = LIMIT_FIELDS.some((k) => a[k] !== undefined) || a.hysteresis !== undefined
        if (limits && prev.type !== 'analog') return textResult(`Point ${prev.tag} is ${prev.type}: limits apply to analog points only.`, true)
        if (limits) {
          // the finite limits after the change must not decrease from lololoLimit to hihihiLimit
          const after = LIMIT_FIELDS.map((k) => [k, num(a[k], num(prev[k], NaN))] as const).filter(
            ([, v]) => Number.isFinite(v)
          )
          for (let i = 1; i < after.length; i++)
            if (after[i][1] < after[i - 1][1])
              return textResult(`${after[i - 1][0]} must not exceed ${after[i][0]}.`, true)
        }
        if (a.substituteValue !== undefined && a.endSubstitution)
          return textResult('Give substituteValue or endSubstitution, not both.', true)
        if (
          a.substituteValue !== undefined &&
          (!['supervised', 'calculated', 'manual'].includes(prev.origin) || !['digital', 'analog'].includes(prev.type))
        )
          return textResult('Only digital and analog points of origin supervised, calculated or manual can be substituted.', true)
        // only the given fields: the server leaves absent ones unchanged
        const props: Record<string, unknown> = {}
        for (const k of ['alarmDisabled', 'annotation', ...LIMIT_FIELDS, 'hysteresis', 'notes'] as const)
          if (a[k] !== undefined) props[k] = a[k]
        if (a.substituteValue !== undefined) {
          props['substituted'] = true
          props['newValue'] = a.substituteValue
        } else if (a.endSubstitution) props['substituted'] = false
        await api.invoke(WRITE_REQUEST, {
          NodesToWrite: [
            {
              NodeId: nodeId({ pointKey: prev._id }),
              AttributeId: ATTR_DESCRIPTION,
              Value: { Type: 12, Body: 'Properties', _Properties: props },
            },
          ],
        })
        const cur: any = await findPoint(mgr, undefined, prev._id)
        const requested: Record<string, unknown> = {}
        for (const k of ['annotation', 'alarmDisabled', ...LIMIT_FIELDS, 'hysteresis', 'notes'] as const)
          if (a[k] !== undefined) requested[k] = a[k]
        if (a.substituteValue !== undefined) {
          requested['value'] = prev.type === 'digital' && prev.origin !== 'manual' ? (a.substituteValue !== 0 ? 1 : 0) : a.substituteValue
          if (prev.origin !== 'manual') requested['substituted'] = true
        } else if (a.endSubstitution) requested['substituted'] = false
        const applied: Record<string, unknown> = {}
        const notApplied: Record<string, unknown> = {}
        for (const [k, v] of Object.entries(requested)) {
          const now = k === 'alarmDisabled' || k === 'substituted' ? !!cur?.[k] : k === 'annotation' || k === 'notes' ? cur?.[k] ?? '' : cur?.[k]
          if (now === v) applied[k] = v
          else notApplied[k] = { requested: v, current: now ?? null }
        }
        return jsonResult({
          tag: prev.tag,
          pointKey: prev._id,
          applied,
          ...(Object.keys(notApplied).length
            ? { notApplied, hint: 'Not applied: no role of the MCP account has the right for that property (enterAnnotations, disableAlarms, enterLimits, enterNotes, substituteValues).' }
            : {}),
          point: cur,
        })
      } catch (e) {
        return errorResult('Error setting point properties', e)
      }
    }
  )

  server.registerTool(
    'suppress_point',
    {
      title: 'Suppress Point',
      description:
        'Shelve a point for some time (level 2: no alarms and fewer values, needs disableAlarms), only limit its ' +
        'traffic in the protocol driver (level 1), or stop its scan (level 3; levels 1 and 3 need controlScan and disableAlarms: ' +
        'the driver sends nothing and the point becomes invalid; only for a point that is known to be useless, e.g. ' +
        'equipment out of service, and when the user asks for it). It ends by itself after the minutes given. ' +
        'Repeat the call to change the level or the end. A protected point (priority 0, protection event, with a ' +
        'command, used by calculations) answers with "confirm": ask the user before repeating with confirmed true.',
      inputSchema: z.object({
        tag: z.string(),
        level: z.union([z.literal(1), z.literal(2), z.literal(3)]).default(2),
        minutes: z.number().min(1).max(129600).describe('Up to 10080 (7 days), or 129600 (90 days) for level 3'),
        reason: z.string().trim().min(1).max(200),
        confirmed: z.boolean().default(false).describe('Only after the user agreed to suppress a protected point'),
      }),
      annotations: { readOnlyHint: false, destructiveHint: true },
    },
    async (args) => {
      try {
        return jsonResult(await api.call('suppressPoint', args))
      } catch (e) {
        return errorResult('Error suppressing the point', e)
      }
    }
  )

  server.registerTool(
    'release_point',
    {
      title: 'Release Point',
      description:
        'End the suppression of a point: its values and alarms work again at once, and a point in alarm raises its ' +
        'alarm. The automatic chatter control leaves the point alone for one hour.',
      inputSchema: z.object({ tag: z.string() }),
      annotations: { readOnlyHint: false, destructiveHint: false },
    },
    async (args) => {
      try {
        return jsonResult(await api.call('releasePoint', args))
      } catch (e) {
        return errorResult('Error releasing the point', e)
      }
    }
  )
}
