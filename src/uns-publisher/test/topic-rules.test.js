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

// The topic rules exist twice: here and in the model validator. They must give
// the same topics. Needs a built src/mcp-json-scada-db (npm run build there).

const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('fs')
const path = require('path')
const { pathToFileURL } = require('url')
const { assetTopic } = require('../lib/topics')

const file = path.join(__dirname, '../../mcp-json-scada-db/dist/jsonscada/data-model.js')

test('same topics as the model validator', { skip: !fs.existsSync(file) && 'mcp-json-scada-db is not built' }, async () => {
  const { unsTopic } = await import(pathToFileURL(file))
  const names = ['P-101', 'São João 5', '_x', '-', '', 'état', 'a'.repeat(80), 'meta', 'Ω', '__a__', 'command']
  const paths = [undefined, '', 'a', 'a/b', 'a//b', 'A', 'a/state', 'a_b-c/1', '1/2/3/4/5/6/7/8', '1/2/3/4/5/6/7/8/9', '-a', 'a'.repeat(65)]
  for (const assetId of names)
    for (const unsPath of paths)
      for (const unsName of [undefined, 'ok', 'No', '', 'kpis']) {
        const inst = { assetId, unsPath, unsName }
        assert.equal(assetTopic(inst).topic ?? null, unsTopic(inst), JSON.stringify(inst))
      }
})
