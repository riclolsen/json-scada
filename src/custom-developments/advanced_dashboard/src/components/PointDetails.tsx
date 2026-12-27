import { useEffect, useMemo, useRef, useState } from 'react'
import { Cross2Icon } from '@radix-ui/react-icons'
import { useRealtimePoints, type RealtimeFeed } from '../hooks/useRealtimePoints'
import { TIME_RANGES } from '../hooks/useHistoricalData'
import { seriesStats } from '../lib/series'
import {
  formatReading,
  formatTimestamp,
  formatValue,
  isGood,
  pointKind,
  pointLimits,
  pointPlace,
  pointTitle,
} from '../lib/viz'
import { TrendChart } from './TrendChart'
import { useTrendLines } from './TrendsView'
import { EmptyState } from './ui/empty-state'
import { ToolButton } from './ui/icon-button'
import { Segmented } from './ui/segmented'
import { AlarmPill, PointFlags, QualityPill } from './ui/status'

interface PointDetailsProps {
  tag: string
  /** The feed of the dashboard; a tag that is not selected gets its own. */
  feed: RealtimeFeed
  slots: Record<string, number>
  selected: boolean
  onToggle: (tag: string) => void
  onClose: () => void
}

export function PointDetails(props: PointDetailsProps) {
  const dialog = useRef<HTMLDialogElement>(null)
  useEffect(() => dialog.current?.showModal(), [])
  return (
    <dialog
      ref={dialog}
      onClose={props.onClose}
      // The backdrop is the dialog itself; its content is a child.
      onClick={(event) => event.target === event.currentTarget && dialog.current?.close()}
      aria-label={`Details of ${props.tag}`}
      className="m-auto max-h-[92vh] w-[min(880px,96vw)] overflow-y-auto rounded-lg border border-hairline bg-surface-1 p-0 text-ink-1 shadow-2xl"
    >
      <Content {...props} onClose={() => dialog.current?.close()} />
    </dialog>
  )
}

function Content({ tag, feed, slots, selected, onToggle, onClose }: PointDetailsProps) {
  const [rangeId, setRangeId] = useState('6h')
  const [cursor, setCursor] = useState<number | null>(null)
  const [zoom, setZoom] = useState<{ from: number; to: number } | null>(null)
  const tags = useMemo(() => [tag], [tag])
  const own = useRealtimePoints(selected ? [] : tags)
  const source = selected ? feed : own
  const minutes = TIME_RANGES.find((range) => range.id === rangeId)?.minutes ?? 360
  const { lines, history } = useTrendLines(tags, source, slots, { minutes })

  const point = source.byName[tag]
  if (!point)
    return (
      <div className="p-4">
        <EmptyState
          title={
            source.status === 'error' ? 'The server does not answer'
            : source.missing.includes(tag) ? 'Tag not found'
            : 'Reading'
          }
          hint={tag}
        />
        <ToolButton onClick={onClose}>Close</ToolButton>
      </div>
    )

  const now = source.lastUpdate?.getTime() ?? Date.now()
  const span = zoom ?? { from: now - minutes * 60_000, to: now }
  const line = lines[tag]
  const kind = pointKind(point)
  const stats = kind === 'analog' ? seriesStats(line.samples, span.from, span.to) : null
  const good = isGood(point.quality)

  const facts: [string, string | undefined][] = [
    ['Tag', point.name],
    ['Description', point.description],
    ['Station and bay', pointPlace(point)],
    ['Origin', point.origin],
    ['Updated', formatTimestamp(point.timestamp)],
    [
      'Alarm limits',
      pointLimits(point)
        .map((limit) => `${limit.label} ${formatValue(limit.value)}`)
        .join(', ') || (kind === 'analog' ? 'None' : undefined),
    ],
    [
      'States',
      kind === 'digital' ?
        `${formatReading(point, 0)} (0), ${formatReading(point, 1)} (1)`
      : undefined,
    ],
    ['Blocking annotation', point.annotation],
    ['Notes', point.notes],
  ]

  return (
    <div className="p-5">
      <div className="flex items-start gap-3">
        <div className="min-w-0 flex-1">
          <h2 className="text-lg font-semibold">{pointTitle(point, tag)}</h2>
          <p className="text-xs text-ink-3">{pointPlace(point)}</p>
        </div>
        <ToolButton onClick={() => onToggle(tag)}>
          {selected ? 'Remove from dashboard' : 'Add to dashboard'}
        </ToolButton>
        <ToolButton onClick={onClose} aria-label="Close" title="Close">
          <Cross2Icon />
        </ToolButton>
      </div>

      <div className="mt-3 flex flex-wrap items-end gap-x-4 gap-y-2">
        <p
          className={`break-all text-4xl font-semibold leading-none tabular-nums ${good ? '' : 'text-ink-3 line-through decoration-2'}`}
        >
          {formatReading(point)}
          {kind === 'analog' && point.unit && (
            <span className="ml-2 text-lg font-normal text-ink-3">{point.unit}</span>
          )}
        </p>
        <span className="flex flex-wrap items-center gap-2">
          {source.status === 'error' && (
            <span className="text-xs font-medium text-status-critical-ink">Not updating</span>
          )}
          <QualityPill quality={point.quality} />
          <AlarmPill point={point} />
          <PointFlags point={point} />
        </span>
      </div>

      {kind !== 'text' && (
        <div className="mt-5">
          <div className="mb-2 flex flex-wrap items-center gap-2">
            <Segmented
              label="Time range"
              options={TIME_RANGES.map((range) => ({ value: range.id, label: range.label }))}
              value={rangeId}
              onChange={(id) => {
                setZoom(null)
                setRangeId(id)
              }}
            />
            {zoom && <ToolButton pressed onClick={() => setZoom(null)}>Leave zoom</ToolButton>}
            {stats && (
              <p className="ml-auto text-xs tabular-nums text-ink-2">
                Min {formatValue(stats.min)} · average {formatValue(stats.avg)} · max{' '}
                {formatValue(stats.max)}
              </p>
            )}
          </div>
          {line.samples.length > 0 ?
            <TrendChart
              lines={[line]}
              from={span.from}
              to={span.to}
              height={kind === 'digital' ? 130 : 260}
              showLimits
              cursor={cursor}
              onCursor={setCursor}
              onZoom={(from, to) => setZoom({ from, to })}
            />
          : <EmptyState title={history.loading ? 'Reading history' : 'No samples in this period'} />}
        </div>
      )}

      <dl className="mt-5 grid grid-cols-[auto_minmax(0,1fr)] gap-x-6 gap-y-1.5 border-t border-hairline pt-4 text-xs">
        {facts
          .filter(([, value]) => value)
          .map(([label, value]) => (
            <div key={label} className="contents">
              <dt className="text-ink-3">{label}</dt>
              <dd className="break-words text-ink-1">{value}</dd>
            </div>
          ))}
      </dl>
    </div>
  )
}
