// Parses a COMTRADE record off the page's thread.
import { parseComtrade } from './parser'

self.onmessage = (e) => {
  try {
    const record = parseComtrade(e.data)
    const buffers = [record.time, ...record.analog, ...record.digital].map((a) => a.buffer)
    self.postMessage({ record }, buffers)
  } catch (err) {
    self.postMessage({ error: err.message || String(err) })
  }
}
