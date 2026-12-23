// Checks of the published High Performance HMI skill. Run after `npm run build`: npm test
import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import path from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { parseDisplay } from '../dist/tools/displays.js'

const here = path.dirname(fileURLToPath(import.meta.url))
const skills = path.resolve(here, '..', '..', '..', '.agents', 'skills')
const skill = path.join(skills, 'high-performance-hmi')
const read = (file) => readFileSync(path.join(skill, file), 'utf8')

test('every shipped skill file exists', () => {
  const source = readFileSync(path.resolve(here, '..', 'src', 'skill-catalog.ts'), 'utf8')
  const list = /const SHIPPED_FILES = \[([\s\S]*?)\]/.exec(source)
  assert.ok(list, 'SHIPPED_FILES not found')
  const files = [...list[1].matchAll(/'([^']+)'/g)].map((m) => m[1])
  assert.ok(files.includes('high-performance-hmi/SKILL.md'))
  for (const file of files) assert.ok(existsSync(path.join(skills, file)), `missing ${file}`)
})

test('SKILL.md has frontmatter and resolvable links', () => {
  const text = read('SKILL.md')
  const front = /^---\n([\s\S]*?)\n---\n/.exec(text)
  assert.ok(front, 'no frontmatter')
  assert.match(front[1], /^name: high-performance-hmi$/m)
  assert.match(front[1], /^description: .{40,}/m)
  for (const file of ['SKILL.md', 'references/alarms.md', 'references/display-hierarchy.md', 'references/widgets.md']) {
    for (const m of read(file).matchAll(/\]\(([^)#]+)(#[^)]*)?\)/g)) {
      if (/^[a-z]+:/.test(m[1])) continue
      assert.ok(existsSync(path.resolve(path.dirname(path.join(skill, file)), m[1])), `${file}: broken link ${m[1]}`)
    }
  }
})

test('widget snippets carry valid markup', () => {
  const labels = [...read('references/widgets.md').matchAll(/inkscape:label='([^']*)'/g)].map((m) => m[1])
  assert.ok(labels.length >= 10)
  for (const label of labels) assert.doesNotThrow(() => JSON.parse('[' + label + ']'), label)
})

test('template is a valid 1920x1080 display with resolved bindings', () => {
  const svg = read('assets/hp-l2-template.svg')
  const d = parseDisplay(svg)
  assert.equal(d.viewBox, '0 0 1920 1080')
  assert.deepEqual(d.invalidLabels, [])
  assert.ok(d.bindings.length >= 20)

  const tags = new Set(d.bindings.flatMap((b) => b.animations.flatMap((a) => a.tags || [])))
  for (const tag of ['AREA1.LT101', 'AREA1.P101.RUN', 'AREA1.P101.TRIP', 'AREA1.FIC101', 'AREA1.PT101']) {
    assert.ok(tags.has(tag), `tag ${tag} not bound`)
  }

  // Every slider needs a <use> clone whose translate gives the full-scale travel.
  for (const b of d.bindings.filter((x) => x.animations.some((a) => a.attr === 'slider'))) {
    const use = new RegExp(`<use[^>]*href="#${b.id}"[^>]*transform="translate\\(-?[\\d.]+,-?[\\d.]+\\)"`)
    assert.match(svg, use, `slider ${b.id} has no <use> clone`)
  }

  // Alarm indicators start hidden and never animate opacity (blinking owns it).
  for (const b of d.bindings.filter((x) => x.id.startsWith('al_'))) {
    assert.match(svg, new RegExp(`id="${b.id}"[^>]*visibility="hidden"`), `${b.id} not hidden`)
  }
  assert.doesNotMatch(svg.replaceAll('&quot;', '"'), /"attr":"opac"|attrib: opacity/)

  const ids = [...svg.matchAll(/\bid="([^"]+)"/g)].map((m) => m[1])
  assert.equal(new Set(ids).size, ids.length, 'duplicate element ids')
})
