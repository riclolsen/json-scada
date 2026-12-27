import { formatTick, viz, type Limit, type Scale } from '../../lib/viz'

const START_ANGLE = 150
const SWEEP = 240
const SIZE = 168
const STROKE = 10
const CENTER = SIZE / 2
const RADIUS = CENTER - STROKE / 2 - 8
/** Room under the arc for the endpoint labels. */
const HEIGHT = SIZE * 0.86

interface ArcGaugeProps {
  value: number
  scale: Scale
  limits: Limit[]
  /** Rendered inside the arc; already formatted by the caller. */
  display: string
  unit: string
  /** Grey the fill when the reading is not trustworthy. */
  muted?: boolean
}

/** Bounded meter. The zones beyond the alarm limits are marked outside the arc. */
export function ArcGauge({ value, scale, limits, display, unit, muted }: ArcGaugeProps) {
  const { min, max, step } = scale
  const fraction = (v: number) =>
    Number.isFinite(v) ? Math.min(1, Math.max(0, (v - min) / (max - min || 1))) : 0
  // The value arc starts at zero when the scale crosses it.
  const base = fraction(0)
  const now = fraction(value)
  const left = polar(RADIUS, 0)
  const right = polar(RADIUS, 1)

  return (
    <svg
      viewBox={`0 0 ${SIZE} ${HEIGHT}`}
      className="mx-auto w-full max-w-[236px]"
      role="img"
      aria-label={`${display} ${unit}, on a scale from ${formatTick(min, step)} to ${formatTick(max, step)}`}
    >
      <path d={arc(RADIUS, 0, 1)} fill="none" stroke={viz.grid} strokeWidth={STROKE} />
      {Number.isFinite(value) && now !== base && (
        <path
          d={arc(RADIUS, Math.min(base, now), Math.max(base, now))}
          fill="none"
          stroke={muted ? viz.ink3 : viz.series1}
          strokeWidth={STROKE}
        />
      )}
      {limits.map((limit) => (
        <path
          key={limit.label}
          d={
            limit.high ?
              arc(RADIUS + STROKE / 2 + 4, fraction(limit.value), 1)
            : arc(RADIUS + STROKE / 2 + 4, 0, fraction(limit.value))
          }
          fill="none"
          stroke={limit.tone === 'critical' ? viz.critical : viz.warning}
          strokeWidth={3}
        >
          <title>{`${limit.label} ${limit.value}`}</title>
        </path>
      ))}
      <text
        x={CENTER}
        y={CENTER + 4}
        textAnchor="middle"
        fill={muted ? viz.ink3 : viz.ink1}
        fontSize={display.length > 8 ? 20 : 26}
        fontWeight={600}
      >
        {display}
      </text>
      <text x={CENTER} y={CENTER + 22} textAnchor="middle" fill={viz.ink3} fontSize={12}>
        {unit}
      </text>
      <text x={left.x} y={left.y + 18} textAnchor="middle" fill={viz.ink3} fontSize={10}>
        {formatTick(min, step)}
      </text>
      <text x={right.x} y={right.y + 18} textAnchor="middle" fill={viz.ink3} fontSize={10}>
        {formatTick(max, step)}
      </text>
    </svg>
  )
}

/** Arc between two fractions of the scale. */
function arc(radius: number, from: number, to: number): string {
  const start = polar(radius, from)
  const end = polar(radius, to)
  const large = (to - from) * SWEEP > 180 ? 1 : 0
  return `M ${start.x} ${start.y} A ${radius} ${radius} 0 ${large} 1 ${end.x} ${end.y}`
}

function polar(radius: number, fraction: number) {
  const angle = ((START_ANGLE + SWEEP * fraction) * Math.PI) / 180
  return { x: CENTER + radius * Math.cos(angle), y: CENTER + radius * Math.sin(angle) }
}
