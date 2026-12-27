import { useMemo } from 'react'
import { Cross2Icon } from '@radix-ui/react-icons'
import type { DataPoint } from '../lib/scadaOpcApi'
import { stepPaths, type Sample } from '../lib/series'
import {
  alarmInfo,
  formatAge,
  formatReading,
  isGood,
  niceScale,
  pointKind,
  pointPlace,
  pointTitle,
  viz,
} from '../lib/viz'
import { cn } from '../lib/utils'
import { AlarmPill, PointFlags, QualityPill } from './ui/status'

interface PointStatsProps {
  points: DataPoint[]
  /** Samples of the last hour, history and live. */
  samples: Record<string, Sample[]>
  /** End of the last hour: the time of the last read. */
  now: number
  onOpen: (tag: string) => void
  onRemove: (tag: string) => void
}

export const SPARK_MS = 3600_000

/** Current value of each tag, with its trend of the last hour. */
export function PointStats({ points, samples, now, onOpen, onRemove }: PointStatsProps) {
  return (
    <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,250px),1fr))] gap-3">
      {points.map((point) => (
        <Tile
          key={point.name}
          point={point}
          samples={samples[point.name] ?? []}
          now={now}
          onOpen={onOpen}
          onRemove={onRemove}
        />
      ))}
    </div>
  )
}

interface TileProps extends Omit<PointStatsProps, 'points' | 'samples'> {
  point: DataPoint
  samples: Sample[]
}

function Tile({ point, samples, now, onOpen, onRemove }: TileProps) {
  const good = isGood(point.quality)
  const alarm = alarmInfo(point)
  const reading = formatReading(point)

  return (
    <article
      className={cn(
        'group relative flex flex-col rounded-lg border bg-surface-1 transition-colors hover:bg-surface-2/60',
        alarm?.tone === 'critical' ? 'border-status-critical'
        : alarm ? 'border-status-warning'
        : 'border-hairline'
      )}
    >
      {/* The whole tile opens the details; the other button sits above it. */}
      <button
        type="button"
        onClick={() => onOpen(point.name)}
        className="absolute inset-0 rounded-lg"
        aria-label={`Details of ${pointTitle(point, point.name)}`}
      />
      <button
        type="button"
        onClick={() => onRemove(point.name)}
        aria-label={`Remove ${point.name}`}
        title="Remove"
        className="absolute right-1.5 top-1.5 z-10 grid h-6 w-6 place-items-center rounded text-ink-3 opacity-0 hover:bg-surface-2 hover:text-ink-1 focus-visible:opacity-100 group-hover:opacity-100 pointer-coarse:opacity-100"
      >
        <Cross2Icon className="h-3.5 w-3.5" />
      </button>

      <div className="px-3.5 pt-3">
        <h3 className="truncate pr-6 text-sm font-medium text-ink-1" title={point.description}>
          {pointTitle(point, point.name)}
        </h3>
        <p className="truncate text-xs text-ink-3" title={point.name}>
          {pointPlace(point) || point.name}
        </p>
        <p
          className={cn(
            'mt-2 truncate font-semibold leading-tight tabular-nums',
            reading.length > 12 ? 'text-lg' : 'text-[28px]',
            good ? 'text-ink-1' : 'text-ink-3 line-through decoration-1'
          )}
          title={good ? undefined : 'The quality is not good: do not rely on this value'}
        >
          {reading}
          {pointKind(point) === 'analog' && point.unit && (
            <span className="ml-1.5 text-sm font-normal text-ink-3">{point.unit}</span>
          )}
        </p>
      </div>

      <Sparkline point={point} samples={samples} now={now} />

      <div className="mt-auto flex flex-wrap items-center gap-x-2 gap-y-1 px-3.5 pb-3">
        <QualityPill quality={point.quality} />
        <AlarmPill point={point} />
        <PointFlags point={point} />
        <span
          className="ml-auto text-xs tabular-nums text-ink-3"
          title={`Updated ${point.timestamp?.toLocaleString() ?? 'never'}`}
        >
          {formatAge(point.timestamp, now)}
        </span>
      </div>
    </article>
  )
}

const WIDTH = 240
const HEIGHT = 40

/** Shape of the last hour. The number above is the headline. */
function Sparkline({ point, samples, now }: { point: DataPoint; samples: Sample[]; now: number }) {
  const from = now - SPARK_MS
  const paths = useMemo(() => {
    const digital = pointKind(point) === 'digital'
    const values = samples.map((sample) => sample.v)
    const scale = digital ? { min: 0, max: 1 } : niceScale(values, 2)
    return stepPaths(
      samples,
      from,
      now,
      now,
      (t) => ((t - from) / SPARK_MS) * WIDTH,
      (v) => HEIGHT - 3 - ((v - scale.min) / (scale.max - scale.min)) * (HEIGHT - 6)
    )
  }, [point, samples, now, from])

  if (pointKind(point) === 'text') return <div style={{ height: HEIGHT }} className="my-1.5" />
  return (
    <svg
      viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
      preserveAspectRatio="none"
      className="my-1.5 block h-10 w-full"
      role="img"
      aria-label="Trend of the last hour"
    >
      <g fill="none" strokeWidth={1.5}>
        <path d={paths.good} stroke={viz.series1} vectorEffect="non-scaling-stroke" />
        <path
          d={paths.bad}
          stroke={viz.ink3}
          strokeDasharray="2 3"
          vectorEffect="non-scaling-stroke"
        />
      </g>
    </svg>
  )
}
