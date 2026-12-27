import type { DataPoint } from '../lib/scadaOpcApi'
import type { Sample } from '../lib/series'
import {
  formatReading,
  gaugeScale,
  isGood,
  pointKind,
  pointLimits,
  pointPlace,
  pointTitle,
} from '../lib/viz'
import { cn } from '../lib/utils'
import { ArcGauge } from './ui/arc-gauge'
import { AlarmPill, PointFlags, QualityPill } from './ui/status'

interface GaugesProps {
  points: DataPoint[]
  /** Samples of the last hour: they give the scale of a point without limits. */
  samples: Record<string, Sample[]>
  onOpen: (tag: string) => void
}

export function Gauges({ points, samples, onOpen }: GaugesProps) {
  return (
    <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,230px),1fr))] gap-3">
      {points.map((point) => {
        const good = isGood(point.quality)
        const limits = pointLimits(point)
        const analog = pointKind(point) === 'analog'
        const on = pointKind(point) === 'digital' && point.value !== 0
        return (
          <article
            key={point.name}
            className="relative flex flex-col rounded-lg border border-hairline bg-surface-1 p-3.5 hover:bg-surface-2/60"
          >
            <button
              type="button"
              onClick={() => onOpen(point.name)}
              className="absolute inset-0 rounded-lg"
              aria-label={`Details of ${pointTitle(point, point.name)}`}
            />
            <h3 className="truncate text-sm font-medium text-ink-1" title={point.description}>
              {pointTitle(point, point.name)}
            </h3>
            <p className="truncate text-xs text-ink-3" title={point.name}>
              {pointPlace(point) || point.name}
            </p>
            <div className="my-2 grid flex-1 place-items-center">
              {analog ?
                <ArcGauge
                  value={point.value}
                  scale={gaugeScale(point, (samples[point.name] ?? []).map((sample) => sample.v))}
                  limits={limits}
                  display={formatReading(point)}
                  unit={point.unit ?? ''}
                  muted={!good}
                />
              : <div className="flex min-h-[120px] max-w-full flex-col items-center justify-center gap-3">
                  {pointKind(point) === 'digital' && (
                    // Position and fill, not colour, tell the two states apart.
                    <span
                      aria-hidden
                      className={cn(
                        'flex h-7 w-14 items-center rounded-full border-2 p-0.5',
                        !good ? 'border-ink-3 opacity-50'
                        : on ? 'justify-end border-accent1 bg-accent1/25'
                        : 'border-ink-3'
                      )}
                    >
                      <span
                        className={cn('h-5 w-5 rounded-full', good && on ? 'bg-accent1' : 'bg-ink-3')}
                      />
                    </span>
                  )}
                  <span
                    className={cn(
                      'max-w-full break-words text-center text-xl font-semibold',
                      good ? 'text-ink-1' : 'text-ink-3 line-through'
                    )}
                  >
                    {formatReading(point)}
                  </span>
                </div>
              }
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <QualityPill quality={point.quality} />
              <AlarmPill point={point} />
              <PointFlags point={point} />
              {analog && (
                <span className="ml-auto text-[11px] text-ink-3">
                  {limits.length > 0 ? 'scale from limits' : 'scale from last hour'}
                </span>
              )}
            </div>
          </article>
        )
      })}
    </div>
  )
}
