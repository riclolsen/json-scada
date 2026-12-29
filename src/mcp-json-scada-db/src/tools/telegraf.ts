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

// Tools of the TELEGRAF driver, through the AdminUI API: its input catalog, the
// plugins of the installed Telegraf, the check and preview of a connection draft and the request to apply what is
// saved. Connections are saved with the protocol connection tools.

import { z } from 'zod'
import type { McpServer } from '@modelcontextprotocol/server'
import { AdminApiClient } from '../jsonscada/admin-api.js'
import {
  TELEGRAF,
  telegrafFindings,
  telegrafInputs,
  telegrafRevisions,
  telegrafSettled,
} from '../jsonscada/telegraf.js'
import { cleanSettings, findConnection } from './connections.js'
import { findDriverInstance } from './drivers.js'
import { errorResult, jsonResult, textResult } from './util.js'

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))

const draftShape = {
  protocolConnectionNumber: z
    .number()
    .int()
    .optional()
    .describe('Existing connection to start from; without it, a new connection is drafted'),
  protocolDriverInstanceNumber: z
    .number()
    .int()
    .min(1)
    .optional()
    .describe('TELEGRAF driver instance (default: that of the connection, or 1)'),
  settings: z
    .record(z.string(), z.any())
    .optional()
    .describe(
      'Connection fields of the draft, as for create_protocol_connection: options (JSON text or object), ' +
        'autoCreateTags, ipAddressLocalBind, ...'
    ),
}
const draftSchema = z.object(draftShape)

// The connection a save with these settings would store; nothing is written.
async function draftOf(api: AdminApiClient, args: z.infer<typeof draftSchema>) {
  let base: any
  if (args.protocolConnectionNumber !== undefined) {
    base = await findConnection(api, args.protocolConnectionNumber)
    if (!base) throw new Error(`connection ${args.protocolConnectionNumber} not found`)
    if (base.protocolDriver !== TELEGRAF)
      throw new Error(`connection ${args.protocolConnectionNumber} belongs to ${base.protocolDriver}`)
  } else {
    const { _id, ...template } = (await api.call('getProtocolConnectionModel'))?.protocolConnection ?? {}
    base = { ...template, name: 'DRAFT' }
  }
  const { stats, ...rest } = base
  return {
    ...rest,
    ...cleanSettings(args.settings),
    protocolDriver: TELEGRAF,
    protocolDriverInstanceNumber:
      args.protocolDriverInstanceNumber ??
      (args.protocolConnectionNumber !== undefined ? base.protocolDriverInstanceNumber : 1),
  }
}

export function registerTelegrafTools(server: McpServer, api: AdminApiClient) {
  server.registerTool(
    'telegraf_list_inputs',
    {
      title: 'List Telegraf Inputs',
      description:
        'List the ready-made inputs of a managed connection of the TELEGRAF driver (cpu, mem, disk, ' +
        'net_response, snmp, mongodb, ...) with their settings and default fields. With plugin, one input ' +
        'with every field, its type and unit. For any other plugin see telegraf_list_plugins. A setting of type secret takes the name of an entry in the ' +
        'secrets file of the node, never the credential.',
      inputSchema: z.object({ plugin: z.string().optional() }),
      annotations: { readOnlyHint: true },
    },
    async ({ plugin }) => {
      try {
        const catalog = await api.call('telegrafCatalog')
        const inputs = telegrafInputs(catalog?.profiles ?? [], plugin)
        if (!inputs) return textResult(`No managed input '${plugin}'. Use telegraf_list_inputs without plugin.`, true)
        return jsonResult(inputs)
      } catch (e) {
        return errorResult('Error reading the Telegraf inputs', e)
      }
    }
  )

  server.registerTool(
    'telegraf_list_plugins',
    {
      title: 'List Telegraf Plugins',
      description:
        'List all input or output plugins of the Telegraf that a TELEGRAF driver instance runs or, with plugin, ' +
        'the settings of one: name, type, documentation and sample, read from the executable. Use them in ' +
        'options as input.config or output.config. A setting marked secret takes {"@secret": "name"}, an entry ' +
        'of the secrets file of the node, never the credential. The instance must be running.',
      inputSchema: z.object({
        kind: z.enum(['inputs', 'outputs']),
        plugin: z.string().optional(),
        protocolDriverInstanceNumber: z.number().int().min(1).default(1),
      }),
      annotations: { readOnlyHint: true },
    },
    async ({ kind, plugin, protocolDriverInstanceNumber }) => {
      try {
        const { error, ...answer } = await api.call('telegrafPlugins', { protocolDriverInstanceNumber, kind, plugin })
        return jsonResult(answer)
      } catch (e) {
        return errorResult('Error reading the Telegraf plugins', e)
      }
    }
  )

  server.registerTool(
    'telegraf_check_connection',
    {
      title: 'Check Telegraf Connection',
      description:
        'Validate a TELEGRAF connection, saved or drafted, with the rules the server and the driver use. ' +
        'Nothing is saved and no device is contacted. A connection with errors can only be saved disabled.',
      inputSchema: draftSchema,
      annotations: { readOnlyHint: true },
    },
    async (args) => {
      try {
        const connection = await draftOf(api, args)
        const { errors, warnings } = await api.call('validateTelegrafConnection', { connection })
        return jsonResult({ valid: !errors?.length, errors, warnings })
      } catch (e) {
        return errorResult('Error checking the Telegraf connection', e)
      }
    }
  )

  server.registerTool(
    'telegraf_preview_connection',
    {
      title: 'Preview Telegraf Connection',
      description:
        'Show the values a TELEGRAF connection, saved or drafted, would store: point address, tag name, type, ' +
        'value and whether the point exists, would be new or conflicts. No point or value is written. The ' +
        'driver instance must be running. A managed input is run once, so its device IS CONTACTED (up to 15 s); ' +
        'an external connection must be saved, applied and enabled, and its next batch is shown (up to 60 s). For ' +
        'an output, Telegraf checks the configuration and the values it would send are shown; NOTHING IS SENT.',
      inputSchema: z.object({
        ...draftShape,
        waitSeconds: z.number().int().min(5).max(110).optional().default(75),
      }),
      annotations: { readOnlyHint: false, destructiveHint: false, openWorldHint: true },
    },
    async ({ waitSeconds, ...args }) => {
      let id: string | undefined
      try {
        const connection = await draftOf(api, args)
        id = (await api.call('previewTelegrafConnection', { connection })).id
        const end = Date.now() + waitSeconds * 1000
        while (Date.now() < end) {
          await sleep(1000)
          const job = await api.call('getTelegrafPreview', { id })
          if (job.status === 'pending' || job.status === 'running') continue
          id = undefined
          if (job.status !== 'done') return textResult(`Preview ${job.status}: ${job.message || 'no reason given'}`, true)
          return jsonResult(job.result)
        }
        return textResult(`No preview result within ${waitSeconds} s; the preview was cancelled.`, true)
      } catch (e) {
        return errorResult('Error previewing the Telegraf connection', e)
      } finally {
        // an unfinished job would hold the instance for other previews
        if (id) await api.call('cancelTelegrafPreview', { id }).catch(() => {})
      }
    }
  )

  server.registerTool(
    'telegraf_apply_configuration',
    {
      title: 'Apply Telegraf Configuration',
      description:
        'Ask a TELEGRAF driver instance to run its saved configuration, without a restart, and report the ' +
        'outcome per connection. It applies EVERY saved change of the instance, also those of other users. ' +
        'Not needed after a save when automatic restart on connection change is on (get_system_settings).',
      inputSchema: z.object({
        protocolDriverInstanceNumber: z.number().int().min(1).default(1),
        waitSeconds: z.number().int().min(0).max(110).optional().default(30),
      }),
      annotations: { readOnlyHint: false, destructiveHint: false, idempotentHint: true },
    },
    async ({ protocolDriverInstanceNumber: number, waitSeconds }) => {
      try {
        const before = await findDriverInstance(api, TELEGRAF, number)
        if (!before) return textResult(`Driver instance ${TELEGRAF} #${number} not found.`, true)
        await api.call('applyProtocolDriverInstance', {
          protocolDriver: TELEGRAF,
          protocolDriverInstanceNumber: number,
        })
        const end = Date.now() + waitSeconds * 1000
        for (;;) {
          const instance = await findDriverInstance(api, TELEGRAF, number)
          const conns = ((await api.call('listProtocolConnections')) as any[]).filter(
            (c) =>
              c.protocolDriver === TELEGRAF &&
              Math.trunc(Number(c.protocolDriverInstanceNumber)) === number &&
              c.enabled !== false
          )
          const settled = conns.every((c) => telegrafSettled(instance, c))
          if (!settled && Date.now() < end) {
            await sleep(2000)
            continue
          }
          return jsonResult({
            revisions: telegrafRevisions(instance),
            applied: settled,
            note: settled
              ? undefined
              : 'Requested, but not confirmed by every connection yet: check that the driver runs (list_driver_processes) and use diagnose_connection.',
            connections: conns.map((c) => ({
              protocolConnectionNumber: c.protocolConnectionNumber,
              name: c.name,
              appliedRevision: c.stats?.configAppliedRevision ?? null,
              isConnected: c.stats?.isConnected ?? null,
              findings: telegrafFindings(instance, c, true),
            })),
          })
        }
      } catch (e) {
        return errorResult('Error applying the Telegraf configuration', e)
      }
    }
  )
}
