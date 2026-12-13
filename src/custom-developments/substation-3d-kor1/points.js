// Regenerate only in a repository checkout. No process values enter the bundle.
import { readFileSync, writeFileSync } from 'node:fs'
const svg = readFileSync('../../../svg/kor1.svg', 'utf8').replaceAll(
  '&quot;',
  '"',
)
const ids = new Set(
  Array.from(svg.matchAll(/(?:%n=|"tag":"|V\[)(\d+)/g), (match) =>
    Number(match[1]),
  ),
)
// Empty symbol groups and display helper points.
for (const id of [26549, 26638, 99989, 99999]) ids.delete(id)
const seed = readFileSync(
  '../../../demo-docker/mongo_seed/files/demo_data.json',
  'utf8',
)
const rows = []
for (const line of seed.trim().split('\n')) {
  const { _id, tag, group1, type, unit, stateTextFalse, stateTextTrue } =
    JSON.parse(line)
  if (group1 !== 'KOR1' || !ids.delete(_id)) continue
  rows.push(
    JSON.stringify([
      _id,
      tag,
      ...(type === 'analog' ? [unit] : [stateTextFalse, stateTextTrue]),
    ]),
  )
}
if (ids.size) throw Error('Unmapped points ' + [...ids])
const output = '[\n  ' + rows.join(',\n  ') + '\n]\n'
if (process.argv.includes('--check')) {
  if (readFileSync('src/points.json', 'utf8') !== output)
    throw Error('Run npm run points')
} else writeFileSync('src/points.json', output)
