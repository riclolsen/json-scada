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

// Read-only check of a Beckhoff ADS connection, stored or draft, and its tag
// addresses. Connections and tags are written by the generic tools.

import { z } from 'zod'
import type { McpServer } from '@modelcontextprotocol/server'
import { ConnectionManager } from '../jsonscada/connection-manager.js'
import { ADS, adsAddressProblem, adsConnectionProblems, adsTagProblems } from '../jsonscada/ads.js'
import { errorResult, jsonResult, notConnectedResult, textResult } from './util.js'

const MAX_TAGS = 20000

const address = z.union([z.string(), z.number()])

export function registerAdsTools(server: McpServer, mgr: ConnectionManager) {
  server.registerTool(
    'ads_check_configuration',
    {
      title: 'Check ADS Configuration',
      description:
        'Check a Beckhoff TwinCAT ADS connection without contacting the PLC or changing anything: AMS NetIDs, ' +
        'router addresses, Secure ADS certificate settings, symbol filters, two connections to one PLC, and ' +
        'the tag addresses. Give connectionNumber for a stored connection (settings, when given, are laid over ' +
        'it as a draft), or settings alone before creating one. addresses checks tag addresses before the tags ' +
        'are created. Variable names and types are only verified by the PLC (stats.tagsRefused). Read the ' +
        'ads-configuration skill for the whole procedure.',
      inputSchema: z.object({
        connectionNumber: z.number().int().optional(),
        settings: z
          .record(z.string(), z.any())
          .optional()
          .describe('protocolConnections fields of a draft, e.g. ipAddresses, amsNetId, amsPort, useSecurity, topics'),
        addresses: z
          .array(
            z.object({
              objectAddress: z.string().describe('Variable name (MAIN.fbTank.fLevel) or direct address (%MW10, 16#4020:100)'),
              asdu: z.string().optional().describe('PLC type, required for a direct address'),
              commonAddress: address.optional().describe('AMS port of the runtime; empty: amsPort'),
              command: z.boolean().optional(),
            })
          )
          .max(1000)
          .optional(),
      }),
      annotations: { readOnlyHint: true },
    },
    async ({ connectionNumber, settings, addresses }) => {
      if (!mgr.status.HintMongoIsConnected) return notConnectedResult()
      if (connectionNumber === undefined && !settings && !addresses)
        return textResult('Give connectionNumber, settings or addresses.', true)
      try {
        const connections = mgr.getProtocolConnectionsCollection()
        let stored: Record<string, any> | null = null
        if (connectionNumber !== undefined) {
          stored = (await connections.findOne({ protocolConnectionNumber: connectionNumber } as any)) as any
          if (!stored) return textResult(`Connection ${connectionNumber} not found.`, true)
          if (stored['protocolDriver'] !== ADS)
            return textResult(`Connection ${connectionNumber} is ${stored['protocolDriver']}, not ADS.`, true)
        }
        const out: Record<string, unknown> = {}
        if (stored || settings) {
          const draft: Record<string, any> = {
            protocolDriverInstanceNumber: 1,
            ...(stored ?? {}),
            ...(settings ?? {}),
            ...(stored ? { protocolConnectionNumber: stored['protocolConnectionNumber'] } : {}),
          }
          const others = await connections.find({ protocolDriver: ADS } as any).toArray()
          out['connection'] = adsConnectionProblems(draft, others as any[])
          if (stored) {
            const tags = await mgr
              .getRealtimeDataCollection()
              .find(
                { protocolSourceConnectionNumber: connectionNumber } as any,
                {
                  projection: {
                    tag: 1,
                    origin: 1,
                    invalidDetectTimeout: 1,
                    protocolSourceCommonAddress: 1,
                    protocolSourceObjectAddress: 1,
                    protocolSourceASDU: 1,
                  },
                }
              )
              .limit(MAX_TAGS)
              .toArray()
            out['tags'] = adsTagProblems(draft, tags)
          }
        }
        if (addresses)
          out['addresses'] = addresses.map((a) => {
            const problem = adsAddressProblem(a)
            return { ...a, ok: !problem, ...(problem ? { problem } : {}) }
          })
        return jsonResult(out)
      } catch (e) {
        return errorResult('Error checking the ADS configuration', e)
      }
    }
  )
}
