// Tags, operator controls, interlocks and alarms of the LIC-101 loop.
// No rendering here: process.test.js checks this file against the PLC project.

// key: [tag, digital]
export const tags = {
  online: ['_System.Conn.LEVELDEMO.Status', true],
  running: ['LEVELDEMO.$running', true],
  scan: ['LEVELDEMO.$scanAvgMs'],
  level: ['TK101.LEVEL'],
  sp: ['LIC101.SP'],
  out: ['LIC101.OUT'],
  dev: ['LIC101.DEV'],
  auto: ['LIC101.AUTO', true],
  manout: ['LIC101.MANOUT'],
  kp: ['LIC101.KP'],
  ti: ['LIC101.TI'],
  td: ['LIC101.TD'],
  devalm: ['LIC101.DEVALM', true],
  ramping: ['LIC101.RAMPING', true],
  ramptime: ['LIC101.RAMP_TIME'],
  valve: ['FV101.POS'],
  inflow: ['FI101.FLOW'],
  outflow: ['FI102.FLOW'],
  demand: ['FI102.DEMAND'],
  dist: ['FI102.DIST', true],
  enable: ['P102.ENABLE', true],
  pump: ['P102.RUNNING', true],
  trip: ['P102.TRIP', true],
  trips: ['P102.TRIPS'],
}
const keyOf = new Map(Object.entries(tags).map(([key, [tag]]) => [tag, key]))
export const tagNames = [...keyOf.keys()]

// Alarm limits of TK101.LEVEL, as drawn on plc_level_control.svg.
export const limits = { hihi: 95, hi: 85, lo: 20, lolo: 10 }

const percent = { min: 0, max: 100, step: 0.5, digits: 1, unit: '%' }
// kind wheel: scrolled value. switch: two positions. button: fixed action.
// key: the value read back from the PLC. A wheel without command only prepares
// the argument of another control.
export const controls = {
  mode: {
    kind: 'switch',
    key: 'auto',
    label: 'LIC-101 mode',
    states: ['MAN', 'AUTO'],
    command: 'LEVELDEMO.Auto.CMD',
  },
  sp: {
    kind: 'wheel',
    key: 'sp',
    label: 'LIC-101 setpoint',
    plate: 'SETPOINT',
    ...percent,
    command: 'LEVELDEMO.SP.CMD',
  },
  manout: {
    kind: 'wheel',
    key: 'manout',
    label: 'LIC-101 manual output',
    plate: 'MANUAL OUT',
    ...percent,
    command: 'LEVELDEMO.ManualOut.CMD',
  },
  target: {
    kind: 'wheel',
    label: 'Ramp target',
    plate: 'RAMP TARGET',
    ...percent,
  },
  ramptime: {
    kind: 'wheel',
    key: 'ramptime',
    label: 'Ramp time',
    plate: 'RAMP TIME',
    min: 1,
    max: 600,
    step: 1,
    digits: 0,
    unit: 's',
    command: 'LEVELDEMO.Ramp_Seconds.CMD',
  },
  ramp: {
    kind: 'button',
    label: 'Start setpoint ramp',
    command: 'LEVELDEMO.Ramp',
  },
  kp: {
    kind: 'wheel',
    key: 'kp',
    label: 'Kp gain',
    plate: 'Kp GAIN',
    min: 0,
    max: 100,
    step: 0.5,
    digits: 1,
    unit: '',
    command: 'LEVELDEMO.Kp.CMD',
  },
  ti: {
    kind: 'wheel',
    key: 'ti',
    label: 'Ti integral time',
    plate: 'Ti INTEGRAL',
    min: 0,
    max: 300,
    step: 1,
    digits: 0,
    unit: 's',
    command: 'LEVELDEMO.Ti.CMD',
  },
  td: {
    kind: 'wheel',
    key: 'td',
    label: 'Td derivative time',
    plate: 'Td DERIVATIVE',
    min: 0,
    max: 60,
    step: 0.1,
    digits: 1,
    unit: 's',
    command: 'LEVELDEMO.Td.CMD',
  },
  pump: {
    kind: 'switch',
    key: 'enable',
    label: 'P-102 pump',
    states: ['DISABLED', 'ENABLED'],
    command: 'LEVELDEMO.PumpEnable.CMD',
  },
  reset: {
    kind: 'button',
    label: 'Reset P-102 trip',
    command: 'LEVELDEMO.ResetTrip',
  },
  demand: {
    kind: 'wheel',
    key: 'demand',
    label: 'FI-102 demand',
    plate: 'DEMAND',
    min: 0,
    max: 150,
    step: 1,
    digits: 1,
    unit: 'm³/h',
    command: 'LEVELDEMO.Demand.CMD',
  },
  dist: {
    kind: 'switch',
    key: 'dist',
    label: 'Demand disturbance',
    states: ['OFF', 'ON'],
    command: 'LEVELDEMO.Disturbance.CMD',
  },
}
for (const [id, control] of Object.entries(controls)) control.id = id

/** Good values by key. Missing, bad or out-of-range digital data is left out. */
export function snapshot(results) {
  const values = {}
  for (const point of results ?? []) {
    const key = keyOf.get(point?.name)
    if (!key || point.quality !== 0 || !Number.isFinite(point.value)) continue
    if (tags[key][1] && point.value !== 0 && point.value !== 1) continue
    values[key] = point.value
  }
  return values
}

export function format(value, digits = 1, blank = '----') {
  if (!Number.isFinite(value)) return blank
  const text = value.toFixed(digits)
  return Number(text) === 0 ? (0).toFixed(digits) : text // no "-0.0"
}

/** Value after turning a wheel: on the step grid and inside the range. */
export function turn(control, value, steps) {
  const { min, max, step } = control
  const grid = Math.round(value / step + steps) * step
  return Number(Math.min(max, Math.max(min, grid)).toFixed(6))
}

/** Why a control cannot be used now, or ''. The PLC keeps the final word. */
export function blocked(control, values) {
  if (!control.command) return ''
  if (values.online !== 1 || values.running !== 1) return 'PLC not available'
  if (control.key && values[control.key] === undefined) return 'No valid reading'
  switch (control.id) {
    case 'manout':
      if (values.auto !== 0) return 'Switch LIC-101 to MAN first'
      break
    case 'sp':
      if (values.ramping !== 0) return 'A setpoint ramp is running'
      break
    case 'ramp':
      if (values.auto !== 1) return 'The ramp needs AUTO mode'
      if (values.ramping !== 0) return 'A setpoint ramp is running'
      break
    case 'reset':
      if (values.trip !== 1) return 'P-102 is not tripped'
      if (!(values.level >= limits.lolo))
        return 'Raise the level to 10 % before resetting'
  }
  return ''
}

/** Seconds to wait for the acknowledgement: the ramp is acked at its end. */
export function ackSeconds(control, values) {
  return control.id === 'ramp' ? (values.ramptime ?? 600) + 20 : 15
}

/** Annunciator windows. on is undefined when the source is not valid. */
export function alarms(values) {
  const { level } = values
  const is = (value) => (value === undefined ? undefined : value === 1)
  const limit =
    level === undefined
      ? undefined
      : level >= limits.hihi
        ? 'HIGH HIGH'
        : level >= limits.hi
          ? 'HIGH'
          : level <= limits.lolo
            ? 'LOW LOW'
            : level <= limits.lo
              ? 'LOW'
              : ''
  const plc =
    values.online === undefined || values.running === undefined
      ? undefined
      : values.online !== 1 || values.running !== 1
  return [
    { id: 'limit', text: 'LEVEL ' + (limit || 'LIMIT'), on: limit === undefined ? undefined : limit !== '', critical: limit === 'HIGH HIGH' || limit === 'LOW LOW' },
    { id: 'trip', text: 'PUMP TRIP', on: is(values.trip), critical: true },
    { id: 'dev', text: 'LEVEL DEVIATION', on: is(values.devalm), critical: false },
    { id: 'plc', text: 'PLC STOPPED', on: plc, critical: true },
  ]
}

// Level change, %/s for each m³/h of net inflow (PctPerM3h of main.st).
export const RATE = 0.01389
const signed = (value, digits = 1) => {
  const text = format(value, digits)
  return Number(text) > 0 ? '+' + text : text
}

/**
 * The loop as numbers and one sentence. The PLC computes OUT = P + I + D and
 * publishes OUT, so P comes from the readings and the rest is I (+ D).
 */
export function explain(values) {
  const { level, sp, out, kp, td, auto, valve, inflow, outflow } = values
  const minus = (a, b) => (a === undefined || b === undefined ? undefined : a - b)
  const error = minus(sp, level)
  const p = kp === undefined || error === undefined ? undefined : kp * error
  const rest = minus(out, p)
  const net = minus(inflow, outflow)
  const rate = net === undefined ? undefined : net * RATE
  const travel = minus(out, valve)
  const moving =
    travel === undefined ? undefined : travel > 0.5 ? 'opening' : travel < -0.5 ? 'closing' : 'holding'
  const trend =
    rate === undefined || level === undefined
      ? undefined
      : Math.abs(net) <= 0.5 || (net > 0 && level >= 100) || (net < 0 && level <= 0)
        ? 'steady'
        : rate > 0
          ? 'rising'
          : 'falling'
  const limited = auto === 1 && (out >= 99.9 || out <= 0.1)
  const result = { error, p, rest, limited, derivative: td > 0, net, rate, moving, trend }
  if ([level, sp, out, auto, valve, net].includes(undefined) || values.online !== 1 || values.running !== 1)
    return { ...result, story: 'Waiting for valid readings from the PLC.' }
  const course = {
    steady: 'so the level holds.',
    rising: `so the level rises ${format(Math.abs(rate), 2)} % each second.`,
    falling: `so the level falls ${format(Math.abs(rate), 2)} % each second.`,
  }[trend]
  const balance =
    trend === 'steady' && Math.abs(net) > 0.5
      ? `The tank is ${level >= 100 ? 'full' : 'empty'}.`
      : Math.abs(net) <= 0.5
        ? `Inlet and outlet are nearly equal, ${course}`
        : `${format(Math.abs(net))} m³/h more flows ${net > 0 ? 'in than out' : 'out than in'}, ${course}`
  const off = values.enable === 0 ? 'The pump is disabled, so nothing leaves the tank. ' : ''
  let story
  if (values.trip === 1)
    story = `The pump tripped on low level, so nothing leaves the tank. ${balance} Reset the trip above ${limits.lolo} %.`
  else if (auto === 0)
    story = `${off}Manual mode: the operator sets the valve to ${format(out)} % and nobody corrects the level. ${balance}`
  else {
    const place =
      Math.abs(error) < 0.2
        ? 'The level is at the setpoint.'
        : `The level is ${format(Math.abs(error))} % ${error > 0 ? 'below' : 'above'} the setpoint.`
    const action =
      out >= 99.9
        ? 'The controller holds the valve fully open.'
        : out <= 0.1
          ? 'The controller holds the valve closed.'
          : { opening: 'The controller is opening the valve.', closing: 'The controller is closing the valve.', holding: `The valve stays near ${format(valve, 0)} %.` }[moving]
    story = `${off}${values.ramping === 1 ? 'The setpoint is ramping. ' : ''}${place} ${action} ${balance}`
  }
  return { ...result, story }
}
export { signed }
