import rows from './points.json' with { type: 'json' }
export const points = rows.map(([id, tag, off, on]) => ({
  id,
  tag,
  off,
  on,
  digital: on !== undefined,
}))
export const byId = new Map(points.map((p) => [p.id, p]))
// Ordered from P to the junction, then from the junction to T.
export const bays = [
  ['AL-17', 2719, 38158, 2720, 2721, 38044, 38045, 38042],
  ['AL-16', 2716, 38055, 2717, 2718, 38017, 38018, 38016],
  ['AL-15', 2713, 38061, 2714, 2715, 38014, 38015, 38013],
  ['AL-14', 2711, 38149, 2712, 2710, 38039, 38040, 38037],
  ['AL-13', 2707, 38053, 2708, 2709, 38007, 38008, 38006],
  ['Transfer', 2722, 38056, 2723, null, 38020, 38021, 38019],
  ['AL-12', 2704, 38052, 2705, 2706, 38004, 38005, 38003],
  ['AL-11', 2701, 38051, 2702, 2703, 38001, 38002, 38000],
].map(([name, upper, breaker, lower, bypass, ...meters], index) => ({
  name,
  x: (index - 3.5) * 9,
  breaker,
  meters,
  devices: [upper, breaker, lower, bypass].filter(Boolean),
  prefix: byId.get(breaker).tag.slice(0, 9),
}))
export const transformer = {
  name: 'TR-1',
  prefix: 'KOR1TR1',
  breaker: 38057,
  devices: [38059, 38058, 38057, 38060],
  meters: [6272, 38031, 38024, 38025, 38022, 38033, 38034, 38032],
}
export const station = {
  name: 'KOR1',
  devices: [],
  meters: [38023, 38035, 38026],
}
export function snapshot(results) {
  const good = new Map()
  for (const p of results)
    if (p?.quality === 0 && Number.isFinite(p.value)) good.set(p.name, p.value)
  const values = new Map()
  for (const { id, tag, digital } of points) {
    const value = good.get(tag)
    if (value !== undefined && (!digital || value === 0 || value === 1))
      values.set(id, value)
  }
  return values
}
export function balance(values) {
  const mw = (id) => values.get(id)
  return Math.abs(
    (mw(38024) - mw(38033)) / 2 -
      bays.reduce((sum, b) => sum + mw(b.meters[0]), 0),
  )
}
export function indications(bay) {
  return points.filter(
    (p) =>
      p.digital && p.tag.startsWith(bay.prefix) && !bay.devices.includes(p.id),
  )
}
export function description(p) {
  const code = p.tag.slice(9)
  if (code.startsWith('XCBR'))
    return 'Breaker ' + code.slice(4, 6) + '-' + code.slice(6, 8)
  if (code.startsWith('XSWI'))
    return (
      (p.id === 38059 ? 'Earth switch ' : 'Switch ') +
      code.slice(4, 6) +
      '-' +
      code.slice(6, 8)
    )
  return (
    {
      'ZTCO----Locl': 'Telecontrol',
      'RREC----Incl': '79 · Recloser',
      'PSTI--N-Excl': '50/51 N',
      'RREC-O': '79 · Operation',
      'PTOC-OF': '51 F',
      'PIOC-OF': '50 F',
      'PTOC-ON': '51 N',
      'PIOC-ON': '50 N',
      'RBRF-O': '62 BF',
      XCCM5201Locl: '52-01 control',
      'RBLK-O': '86 T · Lockout',
      YFA1: 'VF1',
      YFA2: 'VF2',
      ATCC: '90 · Tap relay',
      'ATCC----Manl': '90 · Mode',
      'YCDC----Locl': 'CDC control',
      'YCDC----Blck': 'CDC lock',
    }[code] ?? (code.startsWith('RCTF') ? '43 · Control' : code)
  )
}
