import { normalizePoint } from '../opcClient'
import { pointStream } from '../pointStream'

// The points of one loaded screen.
export function displayStream(keys, jsonKeys, cfg, render, disconnected) {
  const stream = pointStream({ keys, jsonKeys: [...jsonKeys] }, (changes, time, first) => {
    const points = []
    const removed = []
    for (const [id, row] of changes) {
      if (row) points.push(normalizePoint(row, cfg))
      else removed.push(id)
    }
    render(points, removed, time, first)
  }, disconnected)
  return { ...stream, count: keys.length, jsonCount: jsonKeys.size }
}
