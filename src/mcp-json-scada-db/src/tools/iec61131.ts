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

// IEC61131 soft-PLC projects (src/iec61131-go) through the AdminUI API
// (server_realtime_auth /Invoke/auth/iec61131/*, iec61131.controller.js).
// The API compiles with `iec61131-runtime check`, versions, audits and
// enforces the rights: a role with iec61131Deploy has full rights (read, edit,
// save, delete, deploy, rollback); isAdmin alone may all but deploy and roll back. The
// driver nodes pick a deployment up on their next project poll.

import { z } from 'zod'
import type { McpServer } from '@modelcontextprotocol/server'
import { AdminApiClient } from '../jsonscada/admin-api.js'
import { errorResult, jsonResult, textResult } from './util.js'

const API = 'iec61131/'
const NAME = z
  .string()
  .regex(/^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/)
  .describe('Project name (projectName of the IEC61131 connections)')

const projectSchema = z
  .object({
    name: NAME,
    description: z.string().optional(),
    mainTask: z
      .object({
        name: z.string().optional(),
        program: z.string().describe('Source file name of the main program'),
        scanMs: z
          .number()
          .int()
          .min(10)
          .describe('Scan period (the connection scanPeriodMs overrides it)'),
      })
      .describe('Task that runs the main program'),
    tasks: z
      .array(
        z.object({
          name: z.string(),
          program: z.string(),
          scanMs: z.number().int().min(10),
        })
      )
      .optional()
      .describe('Extra cyclic tasks'),
    sources: z
      .array(
        z.object({
          name: z.string().describe('File name, e.g. main.st'),
          language: z
            .enum(['ST', 'LD', 'FBD', 'SFC', 'LIB'])
            .describe('LIB: shared FBs, functions, types'),
          text: z.string(),
        })
      )
      .min(1),
    inputs: z
      .array(
        z.object({
          variable: z
            .string()
            .describe('Global variable that receives the tag'),
          tag: z.string().describe('realtimeData tag name'),
          field: z
            .enum([
              'value',
              'valueString',
              'valueJson',
              'invalid',
              'transient',
              'alarmed',
            ])
            .optional(),
          qualityVariable: z
            .string()
            .optional()
            .describe('BOOL global set when the input is bad'),
        })
      )
      .optional(),
    state: z
      .array(
        z.object({
          variable: z.string(),
          init: z.union([z.number(), z.boolean(), z.string()]).optional(),
          retain: z.boolean().optional(),
          operatorWritable: z
            .boolean()
            .optional()
            .describe('Accepts operator commands (setpoint)'),
        })
      )
      .optional(),
    commandOutputs: z
      .array(
        z.object({
          variable: z.string(),
          commandTag: z.string().describe('Command tag of another driver'),
          mode: z.enum(['rising-edge', 'change']).optional(),
          value: z
            .number()
            .optional()
            .describe('Value sent on a rising edge (default 1)'),
          minIntervalMs: z.number().int().min(0).optional(),
        })
      )
      .optional(),
    tags: z
      .array(
        z.object({
          variable: z
            .string()
            .describe('Variable, member or element path, e.g. Tank.Level'),
          tag: z
            .string()
            .optional()
            .describe('Tag name (default <connection>.<variable>)'),
          description: z.string().optional(),
          group1: z
            .string()
            .optional()
            .describe('Default: the connection name'),
          group2: z.string().optional(),
          group3: z.string().optional(),
          unit: z.string().optional(),
          priority: z.number().int().min(0).max(9).optional(),
          stateTextTrue: z.string().optional(),
          stateTextFalse: z.string().optional(),
          historize: z
            .boolean()
            .optional()
            .describe('false excludes the tag from the historian'),
          alarm: z
            .object({
              state: z
                .enum(['on', 'off', 'change', 'rising', 'none'])
                .optional()
                .describe(
                  'BOOL only: alarm when TRUE (on), FALSE (off), on every change, event on TRUE (rising), none'
                ),
              text: z.string().optional().describe('Alarm text'),
              normalText: z.string().optional(),
              hi: z.number().optional(),
              hihi: z.number().optional(),
              hihihi: z.number().optional(),
              lo: z.number().optional(),
              lolo: z.number().optional(),
              lololo: z.number().optional(),
              hysteresis: z.number().min(0).optional(),
            })
            .optional()
            .describe(
              'Digital alarm (state) or analog limits (hi..lololo), not both'
            ),
        })
      )
      .optional()
      .describe(
        'Tag properties and alarms written to the auto-created tags at every deploy'
      ),
    methods: z
      .array(
        z.object({
          name: z
            .string()
            .regex(/^[A-Za-z_][A-Za-z0-9_]{0,63}$/)
            .describe('Command tag <connection>.<name>, address method:<name>'),
          description: z.string().optional(),
          execute: z.string().describe('BOOL global the driver sets to start'),
          args: z
            .array(z.string())
            .max(32)
            .optional()
            .describe(
              'Globals filled from the command value, or by name from a JSON object in valueString'
            ),
          done: z
            .string()
            .optional()
            .describe('BOOL: success, acknowledges the command'),
          busy: z.string().optional().describe('BOOL: running'),
          error: z.string().optional().describe('BOOL: failure, ack false'),
          errorId: z.string().optional().describe('Error code reported'),
          timeoutMs: z.number().min(100).optional().describe('Default 30000'),
        })
      )
      .optional()
      .describe('PLCopen Execute/Done/Busy/Error methods started by commands'),
  })
  .describe('IEC61131 project, format of src/iec61131-go/README.md')

const diag = (r: any) => ({
  ok: r?.ok === true,
  diagnostics: r?.diagnostics || [],
  variables: (r?.variables || []).length,
})

const statusOf = (p: any) =>
  Object.values(p.deployStatus || {}).map((s: any) => ({
    connection: s.connection,
    node: s.node,
    version: s.version,
    ok: s.ok,
    current: !!p.deployed && s.version === p.deployed.version,
    diagnostics: s.diagnostics || [],
    at: s.at,
  }))

// JSON with sorted keys: stored copies differ in key order
const stable = (v: any): string =>
  Array.isArray(v) ? '[' + v.map(stable).join(',') + ']'
  : v && typeof v === 'object' ?
    '{' +
    Object.keys(v)
      .sort()
      .map((k) => JSON.stringify(k) + ':' + stable(v[k]))
      .join(',') +
    '}'
  : JSON.stringify(v)

// a missing list compares equal to an empty one
const norm = (k: string, v: any) => v ?? (k === 'mainTask' ? null : [])

const connInfo = (c: any) => ({
  connection: c.protocolConnectionNumber,
  name: c.name,
  enabled: c.enabled,
  runMode: c.runMode || 'run',
  running: c.stats?.isConnected === true,
  faulting: c.stats?.faulting,
  deployedVersion: c.stats?.deployedVersion,
  lastError: c.stats?.lastError,
})

export function registerIec61131Tools(server: McpServer, api: AdminApiClient) {
  server.registerTool(
    'iec61131_list_projects',
    {
      title: 'IEC61131 List PLC Projects',
      description:
        'List the IEC 61131-3 soft-PLC projects: saved and deployed versions, the IEC61131 connections running each ' +
        'one (run mode, running, deployed version, last error) and the per-node deploy results. ' +
        'Also lists the connections that load projects from files (projectSource "file"), which this API does not manage. ' +
        'canEdit / canDeploy tell whether the MCP account may save or deploy.',
      inputSchema: z.object({}),
      annotations: { readOnlyHint: true },
    },
    async () => {
      try {
        const r = await api.call(API + 'listProjects')
        return jsonResult({
          projects: (r?.projects || []).map((p: any) => ({
            name: p.name,
            description: p.description,
            version: p.version,
            updatedAt: p.updatedAt,
            updatedBy: p.updatedBy,
            deployed: p.deployed || null,
            unsavedToDeploy: !!p.deployed && p.deployed.hash !== p.hash,
            connections: (p.connections || []).map(connInfo),
            deployStatus: statusOf(p),
          })),
          fileConnections: (r?.fileConnections || []).map(connInfo),
          canEdit: r?.canEdit === true,
          canDeploy: r?.canDeploy === true,
        })
      } catch (e) {
        return errorResult('Error listing IEC61131 projects', e)
      }
    }
  )

  server.registerTool(
    'iec61131_get_project',
    {
      title: 'IEC61131 Get PLC Project',
      description:
        'Read one soft-PLC project: sources, tasks, inputs, state, command outputs, the deployed copy and deploy status. ' +
        'With version, read that deployed version from the history instead. deployed: false leaves out the deployed copy.',
      inputSchema: z.object({
        name: NAME,
        version: z
          .number()
          .int()
          .min(1)
          .optional()
          .describe('A deployed version from the history'),
        deployed: z
          .boolean()
          .optional()
          .default(false)
          .describe('Include the deployed copy'),
      }),
      annotations: { readOnlyHint: true },
    },
    async ({ name, version, deployed }) => {
      try {
        if (version !== undefined) {
          const r = await api.call(API + 'getHistoryVersion', { name, version })
          return jsonResult(r?.project)
        }
        const r = await api.call(API + 'getProject', { name })
        const p = { ...(r?.project || {}) }
        if (!deployed && p.deployed)
          p.deployed = {
            version: p.deployed.version,
            hash: p.deployed.hash,
            at: p.deployed.at,
            by: p.deployed.by,
          }
        return jsonResult(p)
      } catch (e) {
        return errorResult('Error reading the IEC61131 project', e)
      }
    }
  )

  server.registerTool(
    'iec61131_check',
    {
      title: 'IEC61131 Check PLC Project',
      description:
        'Compile a soft-PLC project with the runtime without saving it: diagnostics (source, line, message) and the ' +
        'global variables with their types. Give either project (a full project to check) or name (the saved project).',
      inputSchema: z.object({
        name: NAME.optional(),
        project: projectSchema.optional(),
      }),
      annotations: { readOnlyHint: true },
    },
    async ({ name, project }) => {
      try {
        let p: any = project
        if (!p) {
          if (!name) throw new Error('Give name or project.')
          p = (await api.call(API + 'getProject', { name }))?.project
        }
        const r = await api.call(API + 'checkProject', { project: p })
        return jsonResult({
          ...diag(r?.result),
          variableList: r?.result?.variables || [],
        })
      } catch (e) {
        return errorResult('Error checking the IEC61131 project', e)
      }
    }
  )

  server.registerTool(
    'iec61131_save_project',
    {
      title: 'IEC61131 Save PLC Project',
      description:
        'Save a soft-PLC project as a new version (create: true for a new name). The project is saved even when it ' +
        'does not compile, with the diagnostics returned; saving never changes what the PLCs run (use iec61131_deploy).',
      inputSchema: z.object({
        project: projectSchema,
        create: z.boolean().optional().default(false),
      }),
      annotations: { readOnlyHint: false, destructiveHint: false },
    },
    async ({ project, create }) => {
      try {
        const r = await api.call(API + 'saveProject', { project, create })
        return jsonResult({ version: r?.version, ...diag(r?.result) })
      } catch (e) {
        return errorResult('Error saving the IEC61131 project', e)
      }
    }
  )

  server.registerTool(
    'iec61131_deploy',
    {
      title: 'IEC61131 Deploy PLC Project',
      description:
        'Deploy the saved version of a soft-PLC project (or roll back to rollbackVersion from the history). ' +
        'Every IEC61131 connection running the project loads it on its next poll and changes the live control logic. ' +
        'Without confirm: true this is a dry run: it compiles and reports the version, the changes against the ' +
        'deployed copy and the affected connections. To deploy, call again with confirm: true and version set to the ' +
        'version the dry run reported: a project saved again since then is refused, so only the reviewed version ' +
        'is deployed. Needs a role with the iec61131Deploy right.',
      inputSchema: z.object({
        name: NAME,
        rollbackVersion: z.number().int().min(1).optional(),
        version: z
          .number()
          .int()
          .min(1)
          .optional()
          .describe('With confirm (no rollbackVersion): the saved version the dry run reviewed'),
        comment: z.string().max(500).optional(),
        confirm: z.boolean().optional().default(false),
      }),
      annotations: {
        readOnlyHint: false,
        destructiveHint: true,
        openWorldHint: true,
      },
    },
    async ({ name, rollbackVersion, version, comment, confirm }) => {
      try {
        const cur = (await api.call(API + 'getProject', { name }))?.project
        // a history entry names its project in projectName
        const target =
          rollbackVersion !== undefined ?
            {
              ...(
                await api.call(API + 'getHistoryVersion', {
                  name,
                  version: rollbackVersion,
                })
              )?.project,
              name,
            }
          : cur
        const check = (
          await api.call(API + 'checkProject', { project: target })
        )?.result
        const list = await api.call(API + 'listProjects')
        const conns = (
          (list?.projects || []).find((p: any) => p.name === name)
            ?.connections || []
        ).map(connInfo)
        const old = new Map<string, string>(
          (cur?.deployed?.sources || []).map((s: any) => [s.name, s.text])
        )
        const changes: string[] = []
        if (!cur?.deployed) changes.push('first deployment')
        else {
          for (const s of target?.sources || []) {
            if (!old.has(s.name)) changes.push('added ' + s.name)
            else if (old.get(s.name) !== s.text)
              changes.push('changed ' + s.name)
            old.delete(s.name)
          }
          for (const n of old.keys()) changes.push('removed ' + n)
          for (const k of [
            'mainTask',
            'tasks',
            'inputs',
            'state',
            'commandOutputs',
            'tags',
            'methods',
          ])
            if (
              stable(norm(k, target?.[k])) !== stable(norm(k, cur.deployed[k]))
            )
              changes.push('changed ' + k)
          if (target?.hash && target.hash === cur.deployed.hash)
            changes.push('same as the deployed version')
        }
        const summary = {
          project: name,
          version: rollbackVersion ?? cur?.version,
          deployedVersion: cur?.deployed?.version ?? null,
          changes,
          connections: conns,
          ...diag(check),
        }
        if (!summary.ok)
          return jsonResult({
            deployed: false,
            reason: 'the project has errors',
            ...summary,
          })
        if (!confirm)
          return jsonResult({
            dryRun: true,
            note:
              rollbackVersion !== undefined ?
                'Call again with confirm: true to roll back.'
              : `Call again with confirm: true and version: ${cur?.version} to deploy this version.`,
            ...summary,
          })
        if (rollbackVersion === undefined) {
          if (version === undefined)
            return textResult(
              `Pass version: ${cur?.version} (the version the dry run reviewed) with confirm: true.`,
              true
            )
          if (version !== cur?.version)
            return jsonResult({
              deployed: false,
              reason:
                `the project was saved again: version ${version} was reviewed, the saved version is now ` +
                `${cur?.version}. Run the dry run again to review it.`,
              ...summary,
            })
        }
        const r =
          rollbackVersion !== undefined ?
            await api.call(API + 'rollbackProject', {
              name,
              version: rollbackVersion,
              comment,
            })
          : await api.call(API + 'deployProject', {
              name,
              comment,
              // only the version the caller reviewed (the backend refuses another)
              version,
            })
        return jsonResult({
          ...summary,
          deployed: true,
          previousDeployedVersion: summary.deployedVersion,
          deployedVersion: r?.deployed?.version,
          note: 'Check iec61131_status after the connections poll (a few seconds).',
        })
      } catch (e) {
        return errorResult('Error deploying the IEC61131 project', e)
      }
    }
  )

  server.registerTool(
    'iec61131_status',
    {
      title: 'IEC61131 PLC Status',
      description:
        'Deployment state of the soft-PLC projects: per connection whether it runs, its run mode, faulting flag, ' +
        'deployed version and last error, and per driver node the result of loading the deployed version ' +
        '(current: false means the node still runs an older one). Optionally for one project.',
      inputSchema: z.object({ name: NAME.optional() }),
      annotations: { readOnlyHint: true },
    },
    async ({ name }) => {
      try {
        const r = await api.call(API + 'listProjects')
        const projects = (r?.projects || [])
          .filter((p: any) => !name || p.name === name)
          .map((p: any) => {
            const status = statusOf(p)
            const conns = (p.connections || []).map(connInfo)
            const findings: string[] = []
            if (!p.deployed) findings.push('never deployed')
            if (p.deployed && p.deployed.hash !== p.hash)
              findings.push('the saved version differs from the deployed one')
            if (conns.length === 0)
              findings.push('no connection runs this project')
            for (const c of conns) {
              if (!c.enabled)
                findings.push(`connection ${c.connection} is disabled`)
              else if (!c.running)
                findings.push(`connection ${c.connection} is not running`)
              if (c.runMode === 'stop')
                findings.push(`connection ${c.connection} is in stop mode`)
              if (c.faulting)
                findings.push(
                  `connection ${c.connection} is faulting: ${c.lastError || ''}`
                )
            }
            for (const s of status) {
              if (!s.ok)
                findings.push(
                  `node ${s.node} failed to load version ${s.version}`
                )
              else if (!s.current)
                findings.push(`node ${s.node} runs version ${s.version}`)
            }
            return {
              name: p.name,
              version: p.version,
              deployedVersion: p.deployed?.version ?? null,
              connections: conns,
              deployStatus: status,
              findings,
            }
          })
        if (name && projects.length === 0)
          throw new Error(`Project ${name} not found.`)
        return jsonResult({
          projects,
          fileConnections: (r?.fileConnections || []).map(connInfo),
        })
      } catch (e) {
        return errorResult('Error reading the IEC61131 status', e)
      }
    }
  )
}
