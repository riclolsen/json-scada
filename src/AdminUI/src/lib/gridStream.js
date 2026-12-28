import { normalizeFiltered } from './opcClient'
import { pointStream } from './pointStream'

// Rows of the Tabular Viewer, in the order of the filtered HTTP reads: bays
// of the station, or the alarms with the newest first. Unchanged rows keep
// their identity. render(rows, time) gets the whole list.
export function gridStream({ station, bay, onlyAlarms }, cfg, render, disconnected, heartbeat) {
  const points = new Map()
  const byAlarm = (a, b) => b.alarmed - a.alarmed || b.time - a.time
  const byBay = (a, b) => (a.row.bay < b.row.bay ? -1 : a.row.bay > b.row.bay ? 1 : 0)

  const filter = { group1: station || '', group2: bay || '', alarms: onlyAlarms }
  return pointStream({ filter }, (changes, time) => {
    for (const [id, result] of changes) {
      const row = result && normalizeFiltered(result, station, cfg, true)
      if (row) {
        const { alarmed, timeTagAlarm } = result._Properties
        points.set(id, { row, alarmed: alarmed ? 1 : 0, time: Date.parse(timeTagAlarm) || 0 })
      }
      else points.delete(id)
    }
    const list = [...points.values()].sort(onlyAlarms ? byAlarm : byBay)
    render(list.map((p) => p.row), time)
  }, disconnected, heartbeat)
}
