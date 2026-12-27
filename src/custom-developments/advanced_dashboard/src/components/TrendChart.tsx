import {
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
  type PointerEvent,
} from 'react'
import type { DataPoint } from '../lib/scadaOpcApi'
import { sampleAt, seriesStats, stepPaths, timeTicks, type Sample } from '../lib/series'
import {
  formatReading,
  formatTick,
  niceScale,
  pointKind,
  pointLimits,
  pointPlace,
  pointTitle,
  viz,
} from '../lib/viz'

export interface TrendLine {
  tag: string
  point: DataPoint | undefined
  color: string
  samples: Sample[]
  /** The last value is known to hold until here (epoch ms). */
  until: number
}

interface TrendChartProps {
  /** Lines of one chart share the axis: same unit, no repeated colour. */
  lines: TrendLine[]
  from: number
  to: number
  height?: number
  showLimits: boolean
  /** Time under the pointer, shared by the charts on screen. */
  cursor: number | null
  onCursor: (t: number | null) => void
  /** Called with the dragged interval. */
  onZoom?: (from: number, to: number) => void
  /** Tag to bring forward. */
  emphasis?: string | null
}

const MARGIN = { top: 12, right: 16, bottom: 24 }

/** Step lines of live and historical samples, with a crosshair and drag to zoom. */
export function TrendChart({
  lines,
  from,
  to,
  height = 240,
  showLimits,
  cursor,
  onCursor,
  onZoom,
  emphasis,
}: TrendChartProps) {
  const box = useRef<HTMLDivElement>(null)
  const [width, setWidth] = useState(0)
  const [drag, setDrag] = useState<{ start: number; end: number } | null>(null)
  const [hovered, setHovered] = useState(false)
  const clip = useId()

  useEffect(() => {
    const element = box.current
    if (!element) return
    const observer = new ResizeObserver(([entry]) => setWidth(entry.contentRect.width))
    observer.observe(element)
    return () => observer.disconnect()
  }, [])

  const digital = lines.length === 1 && pointKind(lines[0].point) === 'digital'
  const limits = useMemo(
    // Limits belong to one point: with several lines they would be ambiguous.
    () => (showLimits && lines.length === 1 ? pointLimits(lines[0].point) : []),
    [showLimits, lines]
  )

  const scale = useMemo(() => {
    if (digital) return { min: -0.2, max: 1.2, step: 1, ticks: [0, 1] }
    const values = limits.map((limit) => limit.value)
    for (const line of lines) {
      const stats = seriesStats(line.samples, from, Math.min(to, line.until))
      if (stats) values.push(stats.min, stats.max)
    }
    return niceScale(values)
  }, [digital, lines, limits, from, to])

  const left = digital ? 84 : 56
  const plotWidth = Math.max(0, width - left - MARGIN.right)
  const plotHeight = height - MARGIN.top - MARGIN.bottom
  const x = (t: number) => left + ((t - from) / (to - from)) * plotWidth
  const y = (v: number) =>
    MARGIN.top + (1 - (v - scale.min) / (scale.max - scale.min)) * plotHeight
  const timeAt = (px: number) =>
    from + (Math.min(Math.max(px - left, 0), plotWidth) / (plotWidth || 1)) * (to - from)

  const paths = useMemo(
    () =>
      plotWidth <= 0 ?
        []
      : lines.map((line) => stepPaths(line.samples, from, to, line.until, x, y)),
    // x and y are functions of these.
    [lines, from, to, plotWidth, plotHeight, scale, left]
  )

  const { ticks, step } = timeTicks(from, to, Math.max(2, Math.floor(plotWidth / 90)))
  const single = lines.length === 1 ? lines[0].point : undefined

  const pointerTime = (event: PointerEvent) =>
    timeAt(event.clientX - (box.current?.getBoundingClientRect().left ?? 0))

  const onKeyDown = (event: KeyboardEvent) => {
    const move = { ArrowLeft: -1, ArrowRight: 1 }[event.key]
    if (move) {
      event.preventDefault()
      const jump = ((to - from) / 100) * (event.shiftKey ? 10 : 1)
      setHovered(true)
      onCursor(Math.min(to, Math.max(from, (cursor ?? to) + move * jump)))
    } else if (event.key === 'Escape' && cursor !== null) {
      // Not also the dialog that may hold the chart.
      event.preventDefault()
      setHovered(false)
      onCursor(null)
    }
  }

  const visibleCursor = cursor !== null && cursor >= from && cursor <= to ? cursor : null

  return (
    <div
      ref={box}
      className="relative w-full select-none rounded"
      style={{ height, touchAction: 'pan-y' }}
      tabIndex={0}
      role="img"
      aria-label={`Trend of ${lines.map((line) => pointTitle(line.point, line.tag)).join(', ')}. Use the left and right arrow keys to read the values.`}
      onKeyDown={onKeyDown}
      onBlur={() => {
        setHovered(false)
        onCursor(null)
      }}
      onPointerDown={(event) => {
        if (!onZoom || event.button !== 0 || event.pointerType === 'touch') return
        event.currentTarget.setPointerCapture(event.pointerId)
        const t = pointerTime(event)
        setDrag({ start: t, end: t })
      }}
      onPointerMove={(event) => {
        const t = pointerTime(event)
        setHovered(true)
        onCursor(t)
        if (drag) setDrag({ ...drag, end: t })
      }}
      onPointerUp={() => {
        if (!drag) return
        setDrag(null)
        const [start, end] = [Math.min(drag.start, drag.end), Math.max(drag.start, drag.end)]
        // A click is not a drag, and less than a second cannot be read.
        if (x(end) - x(start) > 8 && end - start >= 1000) onZoom?.(start, end)
      }}
      onPointerCancel={() => setDrag(null)}
      onPointerLeave={() => {
        setHovered(false)
        onCursor(null)
      }}
    >
      {width > 0 && (
        <svg width={width} height={height} className="block" aria-hidden>
          <clipPath id={clip}>
            <rect x={left} y={MARGIN.top - 3} width={plotWidth} height={plotHeight + 6} />
          </clipPath>

          {scale.ticks.map((tick) => (
            <g key={tick}>
              <line
                x1={left}
                x2={left + plotWidth}
                y1={y(tick)}
                y2={y(tick)}
                stroke={viz.grid}
              />
              <text
                x={left - 8}
                y={y(tick) + 4}
                textAnchor="end"
                fontSize={11}
                fill={viz.ink3}
                className="tabular-nums"
              >
                {digital ? shorten(formatReading(single, tick), 12) : formatTick(tick, scale.step)}
              </text>
            </g>
          ))}
          <line
            x1={left}
            x2={left + plotWidth}
            y1={MARGIN.top + plotHeight}
            y2={MARGIN.top + plotHeight}
            stroke={viz.axis}
          />
          {ticks.map((tick) => (
            <text
              key={tick}
              x={Math.min(x(tick), width - 22)}
              y={height - 7}
              textAnchor="middle"
              fontSize={11}
              fill={viz.ink3}
              className="tabular-nums"
            >
              {timeLabel(tick, step)}
            </text>
          ))}

          <g clipPath={`url(#${clip})`}>
            {limits.map((limit) => (
              <g key={limit.label}>
                <line
                  x1={left}
                  x2={left + plotWidth}
                  y1={y(limit.value)}
                  y2={y(limit.value)}
                  stroke={limit.tone === 'critical' ? viz.critical : viz.warning}
                  strokeDasharray="6 4"
                />
                <text
                  x={left + 6}
                  y={y(limit.value) + (limit.high ? 13 : -5)}
                  fontSize={11}
                  fill={viz.ink2}
                >
                  {limit.label} {formatReading(single, limit.value)}
                </text>
              </g>
            ))}
            {paths.map((path, index) => {
              const line = lines[index]
              const dim = Boolean(emphasis) && emphasis !== line.tag
              return (
                <g key={line.tag} fill="none" opacity={dim ? 0.2 : 1}>
                  <path d={path.bad} stroke={viz.ink3} strokeWidth={2} strokeDasharray="2 3" />
                  <path
                    d={path.good}
                    stroke={line.color}
                    strokeWidth={emphasis === line.tag ? 3 : 2}
                    strokeLinejoin="round"
                  />
                </g>
              )
            })}
          </g>

          {drag && (
            <rect
              x={Math.min(x(drag.start), x(drag.end))}
              y={MARGIN.top}
              width={Math.abs(x(drag.end) - x(drag.start))}
              height={plotHeight}
              fill={viz.series1}
              opacity={0.18}
            />
          )}

          {visibleCursor !== null && (
            <>
              <line
                x1={x(visibleCursor)}
                x2={x(visibleCursor)}
                y1={MARGIN.top}
                y2={MARGIN.top + plotHeight}
                stroke={viz.ink3}
              />
              {lines.map((line) => {
                const sample = sampleAt(line.samples, visibleCursor, line.until)
                return sample && Number.isFinite(sample.v) ?
                    <circle
                      key={line.tag}
                      cx={x(visibleCursor)}
                      cy={y(sample.v)}
                      r={4}
                      fill={sample.good ? line.color : viz.ink3}
                      stroke={viz.surface1}
                      strokeWidth={2}
                    />
                  : null
              })}
            </>
          )}
        </svg>
      )}

      {hovered && visibleCursor !== null && !drag && (
        <div
          className="pointer-events-none absolute top-3 z-10 max-w-[min(380px,60%)] rounded-md border border-hairline bg-surface-2 px-3 py-2 text-xs shadow-lg"
          style={
            x(visibleCursor) < width / 2 ?
              { left: x(visibleCursor) + 12 }
            : { right: width - x(visibleCursor) + 12 }
          }
        >
          <p className="tabular-nums text-ink-3">{new Date(visibleCursor).toLocaleString()}</p>
          <ul className="mt-1 space-y-0.5">
            {lines.map((line) => {
              const sample = sampleAt(line.samples, visibleCursor, line.until)
              return (
                <li key={line.tag} className="flex items-center gap-2">
                  <span
                    className="h-0.5 w-3 shrink-0 rounded"
                    style={{ background: line.color }}
                  />
                  <span className="min-w-0 truncate text-ink-2">
                    {pointTitle(line.point, line.tag)}
                    {lines.length > 1 && (
                      <span className="text-ink-3"> {pointPlace(line.point)}</span>
                    )}
                  </span>
                  <span className="ml-auto whitespace-nowrap pl-2 font-medium tabular-nums text-ink-1">
                    {sample ? readingText(line.point, sample) : 'no data'}
                  </span>
                </li>
              )
            })}
          </ul>
        </div>
      )}
    </div>
  )
}

export function readingText(point: DataPoint | undefined, sample: Sample): string {
  const unit = pointKind(point) === 'analog' && point?.unit ? ` ${point.unit}` : ''
  return `${formatReading(point, sample.v)}${unit}${sample.good ? '' : ' (bad)'}`
}

function shorten(text: string, length: number): string {
  return text.length > length ? `${text.slice(0, length - 1)}…` : text
}

function timeLabel(t: number, step: number): string {
  const date = new Date(t)
  if (step >= 86400_000 || (date.getHours() === 0 && date.getMinutes() === 0 && step >= 60_000))
    return date.toLocaleDateString(undefined, { month: 'short', day: 'numeric' })
  return date.toLocaleTimeString(undefined, {
    hour: '2-digit',
    minute: '2-digit',
    ...(step < 60_000 ? { second: '2-digit' } : {}),
  })
}
