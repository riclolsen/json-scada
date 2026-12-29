// Index actual point reads, including computed script keys and conditional
// expressions. Re-evaluation replaces the previous dependencies of that job.
export class SageUpdates {
  constructor() {
    this.byPoint = new Map()
    this.periodic = new Set()
    this.order = 0
  }

  add(run, clock = false) {
    const job = { run, clock, order: this.order++, keys: new Set() }
    this.evaluate(job)
  }

  read(tag) {
    if (!this.current || tag == null) return
    const name = String(tag).trim()
    if (!name || /^[!#%]/.test(name)) return
    const key = /^-?\d+$/.test(name) ? Number(name) : name
    this.current.keys.add(key)
  }

  evaluate(job) {
    const previous = job.keys
    job.keys = new Set()
    this.current = job
    try {
      job.run()
    } finally {
      this.current = null
    }
    for (const key of previous) {
      if (job.keys.has(key)) continue
      const jobs = this.byPoint.get(key)
      jobs.delete(job)
      if (!jobs.size) this.byPoint.delete(key)
    }
    for (const key of job.keys) {
      if (!this.byPoint.has(key)) this.byPoint.set(key, new Set())
      this.byPoint.get(key).add(job)
    }
    if (job.clock || !job.keys.size) this.periodic.add(job)
    else this.periodic.delete(job)
  }

  flush(changed, tick) {
    const pending = new Set(tick ? this.periodic : [])
    for (const key of changed) {
      const jobs = this.byPoint.get(key)
      if (jobs) for (const job of jobs) pending.add(job)
    }
    // Preserve authored order when several bindings consume the same batch.
    for (const job of [...pending].sort((a, b) => a.order - b.order)) this.evaluate(job)
  }
}
