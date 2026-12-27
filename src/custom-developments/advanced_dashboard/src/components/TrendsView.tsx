import { useMemo, useRef, useState } from 'react'
import { DownloadIcon, ReloadIcon, ResetIcon } from '@radix-ui/react-icons'
import type { RealtimeFeed } from '../hooks/useRealtimePoints'
import {
  TIME_RANGES,
  useHistoricalData,
  type HistoryWindow,
} from '../hooks/useHistoricalData'
import {
  appendLive,
  groupTags,
  sampleAt,
  seriesStats,
  type ChartGroup,
  type Grouping,
} from '../lib/series'
import {
  formatValue,
  pointKind,
  pointPlace,
  pointTitle,
  seriesColor,
  toCsv,
} from '../lib/viz'
import { downloadText, fileStamp } from '../lib/browser'
import { readingText, TrendChart, type TrendLine } from './TrendChart'
import { EmptyState } from './ui/empty-state'
import { FIELD, ToolButton } from './ui/icon-button'
import { Panel } from './ui/panel'
import { Segmented } from './ui/segmented'

const GROUPINGS: { value: Grouping; label: string }[] = [
  { value: 'unit', label: 'By unit' },
  { value: 'separate', label: 'Separate' },
  { value: 'together', label: 'Together' },
]

interface TrendsViewProps {
  tags: string[]
  feed: RealtimeFeed
  slots: Record<string, number>
  now: number
  onOpen: (tag: string) => void
}

/** Lines of some tags: history, then the live changes that are newer. */
export function useTrendLines(
  tags: string[],
  feed: RealtimeFeed,
  slots: Record<string, number>,
  window_: HistoryWindow
) {
  const history = useHistoricalData(tags, window_)
  const live = 'minutes' in window_
  const lines = useMemo(() => {
    const byTag: Record<string, TrendLine> = {}
    for (const tag of tags) {
      const past = history.series[tag]
      const samples =
        live && !past?.truncated ?
          appendLive(past?.samples ?? [], feed.trends[tag] ?? [])
        : (past?.samples ?? [])
      const lastSample = samples[samples.length - 1]?.t ?? 0
      byTag[tag] = {
        tag,
        point: feed.byName[tag],
        color: seriesColor(slots[tag]),
        samples,
        // Past its last sample a value is only known while it is being read.
        until:
          past?.truncated ? lastSample
          : !live ? window_.to
          : Math.max(lastSample, feed.byName[tag] ? (feed.lastUpdate?.getTime() ?? 0) : 0),
      }
    }
    return byTag
    // `live` and `window_.to` are part of what the history was read for.
  }, [tags, history.series, feed.trends, feed.byName, feed.lastUpdate, slots])
  return { lines, history }
}

export function TrendsView({ tags, feed, slots, now, onOpen }: TrendsViewProps) {
  const [rangeId, setRangeId] = useState('1h')
  const [custom, setCustom] = useState<{ from: number; to: number } | null>(null)
  const [zoom, setZoom] = useState<{ from: number; to: number } | null>(null)
  const [grouping, setGrouping] = useState<Grouping>('unit')
  const [showLimits, setShowLimits] = useState(true)
  const [cursor, setCursor] = useState<number | null>(null)
  const [emphasis, setEmphasis] = useState<string | null>(null)
  // First level seen of each tag: charts must not regroup as the values move.
  const levels = useRef(new Map<string, number>())

  const plottable = useMemo(
    () => tags.filter((tag) => feed.byName[tag] && pointKind(feed.byName[tag]) !== 'text'),
    [tags, feed.byName]
  )
  const minutes = TIME_RANGES.find((range) => range.id === rangeId)?.minutes ?? 60
  const window_: HistoryWindow = custom ?? { minutes }
  const { lines, history } = useTrendLines(plottable, feed, slots, window_)

  const full = custom ?? { from: now - minutes * 60_000, to: now }
  const span = zoom ?? full

  for (const tag of plottable) {
    const value = feed.byName[tag]?.value
    if (value && Number.isFinite(value) && !levels.current.has(tag)) levels.current.set(tag, value)
  }
  const groups = groupTags(
    plottable.map((tag) => ({
      tag,
      unit: feed.byName[tag]?.unit ?? '',
      digital: pointKind(feed.byName[tag]) === 'digital',
      slot: slots[tag] ?? 0,
      level: levels.current.get(tag),
    })),
    grouping
  )

  const exportCsv = () =>
    downloadText(
      `trends-${fileStamp()}.csv`,
      toCsv([
        ['Time', 'Tag', 'Description', 'Value', 'Unit', 'Quality'],
        ...plottable.flatMap((tag) =>
          lines[tag].samples
            // The value in effect at the start is older than the window.
            .filter((sample) => sample.t >= span.from && sample.t <= span.to)
            .map((sample) => [
              new Date(sample.t).toISOString(),
              tag,
              feed.byName[tag]?.description,
              sample.v,
              feed.byName[tag]?.unit,
              sample.good ? 'Good' : 'Bad',
            ])
        ),
      ])
    )

  if (plottable.length === 0)
    return (
      <Panel>
        <EmptyState title="Nothing to plot" hint="Texts have no trend. Pick analog or digital tags." />
      </Panel>
    )

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <Segmented
          label="Time range"
          options={[
            ...TIME_RANGES.map((range) => ({ value: range.id, label: range.label })),
            { value: 'custom', label: 'Dates' },
          ]}
          value={custom ? 'custom' : rangeId}
          onChange={(id) => {
            setZoom(null)
            if (id === 'custom') setCustom({ from: full.from, to: full.to })
            else {
              setCustom(null)
              setRangeId(id)
            }
          }}
        />
        {custom && <DateSpan span={custom} onChange={(next) => (setZoom(null), setCustom(next))} />}
        <Segmented label="Charts" options={GROUPINGS} value={grouping} onChange={setGrouping} />
        <ToolButton pressed={showLimits} onClick={() => setShowLimits(!showLimits)}>
          Limits
        </ToolButton>
        {zoom && (
          <ToolButton onClick={() => setZoom(null)} pressed>
            <ResetIcon aria-hidden /> Leave zoom
          </ToolButton>
        )}
        <span className="ml-auto flex items-center gap-2">
          {history.loading && (
            <span role="status" className="text-xs text-ink-3">
              Reading history
            </span>
          )}
          <ToolButton onClick={history.refresh} aria-label="Read the history again" title="Read the history again">
            <ReloadIcon />
          </ToolButton>
          <ToolButton onClick={exportCsv}>
            <DownloadIcon aria-hidden /> CSV
          </ToolButton>
        </span>
      </div>

      <div className={`grid items-start gap-3 ${groups.length > 1 ? '2xl:grid-cols-2' : ''}`}>
        {groups.map((group) => (
          <TrendPanel
            key={group.key}
            group={group}
            lines={lines}
            span={span}
            tall={groups.length === 1}
            truncated={group.tags.some((tag) => history.series[tag]?.truncated)}
            loading={group.tags.some((tag) => !history.series[tag])}
            showLimits={showLimits}
            cursor={cursor}
            onCursor={setCursor}
            onZoom={(from, to) => setZoom({ from, to })}
            emphasis={emphasis}
            onEmphasis={setEmphasis}
            onOpen={onOpen}
          />
        ))}
      </div>
      <p className="text-xs text-ink-3">
        Drag across a chart to zoom. The historian keeps changes, so each value holds until the
        next one. Dashed grey: quality not good.
      </p>
    </div>
  )
}

interface TrendPanelProps {
  group: ChartGroup
  lines: Record<string, TrendLine>
  span: { from: number; to: number }
  tall: boolean
  truncated: boolean
  loading: boolean
  showLimits: boolean
  cursor: number | null
  onCursor: (t: number | null) => void
  onZoom: (from: number, to: number) => void
  emphasis: string | null
  onEmphasis: (tag: string | null) => void
  onOpen: (tag: string) => void
}

function TrendPanel({ group, lines: byTag, span, ...props }: TrendPanelProps) {
  const lines = group.tags.map((tag) => byTag[tag]).filter(Boolean)
  const digital = pointKind(lines[0]?.point) === 'digital'
  const empty = lines.every(
    (line) => line.samples.length === 0 || line.samples[0].t > span.to || line.until < span.from
  )
  const at = props.cursor
  const cursorOn = at !== null && at >= span.from && at <= span.to

  return (
    <Panel className="min-w-0">
      <div className="px-2 pt-3">
        {empty ?
          <EmptyState
            title={props.loading ? 'Reading history' : 'No samples in this period'}
            hint={props.loading ? undefined : 'These points may not be recorded, or the historian does not answer.'}
          />
        : <TrendChart
            lines={lines}
            from={span.from}
            to={span.to}
            height={digital ? 130 : props.tall ? 420 : 240}
            showLimits={props.showLimits}
            cursor={props.cursor}
            onCursor={props.onCursor}
            onZoom={props.onZoom}
            emphasis={group.tags.includes(props.emphasis ?? '') ? props.emphasis : null}
          />
        }
        {props.truncated && (
          <p className="px-2 pb-1 text-xs text-status-warning-ink">
            Too many samples: the newest part is still missing. Choose a shorter period.
          </p>
        )}
      </div>

      {/* Legend, readout and numbers of the chart in one place. */}
      <div className="overflow-x-auto px-2 pb-2">
        <table className="w-full text-xs">
          <thead className="text-ink-3">
            <tr>
              <th scope="col" className="px-2 py-1 text-left font-medium">
                {group.unit ? `In ${group.unit}` : ''}
              </th>
              <th scope="col" className="w-24 whitespace-nowrap px-2 py-1 text-right font-medium">
                {cursorOn ? 'At cursor' : 'Last'}
              </th>
              {!digital && ['Min', 'Average', 'Max'].map((label) => (
                <th key={label} scope="col" className="hidden w-16 px-2 py-1 text-right font-medium sm:table-cell">
                  {label}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {lines.map((line) => {
              const end = Math.min(span.to, line.until)
              const sample = sampleAt(line.samples, cursorOn ? at : end, line.until)
              const stats = digital ? null : seriesStats(line.samples, span.from, end)
              return (
                <tr
                  key={line.tag}
                  onPointerEnter={() => props.onEmphasis(line.tag)}
                  onPointerLeave={() => props.onEmphasis(null)}
                  className="hover:bg-surface-2"
                >
                  <td className="max-w-0 px-2 py-1">
                    <button
                      type="button"
                      onClick={() => props.onOpen(line.tag)}
                      title={`${line.point?.description ?? ''}\n${line.tag}`}
                      className="flex w-full items-center gap-2 text-left"
                    >
                      <span
                        className="h-1 w-4 shrink-0 rounded"
                        style={{ background: line.color }}
                        aria-hidden
                      />
                      <span className="truncate text-ink-1">{pointTitle(line.point, line.tag)}</span>
                      <span className="min-w-0 shrink-[20] truncate text-ink-3">
                        {pointPlace(line.point)}
                      </span>
                    </button>
                  </td>
                  <td className="whitespace-nowrap px-2 py-1 text-right font-medium tabular-nums text-ink-1">
                    {sample ? readingText(line.point, sample) : '--'}
                  </td>
                  {!digital && [stats?.min, stats?.avg, stats?.max].map((value, index) => (
                    <td key={index} className="hidden px-2 py-1 text-right tabular-nums text-ink-2 sm:table-cell">
                      {formatValue(value)}
                    </td>
                  ))}
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
    </Panel>
  )
}

/** Local date and time as the value of a datetime-local input. */
function toInput(t: number): string {
  return new Date(t - new Date(t).getTimezoneOffset() * 60_000).toISOString().slice(0, 16)
}

function DateSpan({
  span,
  onChange,
}: {
  span: { from: number; to: number }
  onChange: (span: { from: number; to: number }) => void
}) {
  const [from, setFrom] = useState(() => toInput(span.from))
  const [to, setTo] = useState(() => toInput(span.to))
  const next = { from: new Date(from).getTime(), to: new Date(to).getTime() }
  const valid = next.from < next.to
  return (
    <form
      className="flex flex-wrap items-center gap-2"
      onSubmit={(event) => {
        event.preventDefault()
        if (valid) onChange(next)
      }}
    >
      <input type="datetime-local" aria-label="From" value={from} onChange={(event) => setFrom(event.target.value)} className={FIELD} />
      <span className="text-xs text-ink-3">to</span>
      <input type="datetime-local" aria-label="To" value={to} onChange={(event) => setTo(event.target.value)} className={FIELD} />
      <ToolButton type="submit" disabled={!valid} title={valid ? undefined : 'The start must be before the end'}>
        Show
      </ToolButton>
    </form>
  )
}
