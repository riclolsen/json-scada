import { useMemo, useState } from 'react'
import { Cross2Icon, DownloadIcon } from '@radix-ui/react-icons'
import type { DataPoint } from '../lib/scadaOpcApi'
import { seriesStats, type Sample } from '../lib/series'
import {
  alarmInfo,
  formatAge,
  formatReading,
  formatValue,
  isGood,
  pointKind,
  pointLimits,
  pointPlace,
  pointTitle,
  qualityInfo,
  toCsv,
} from '../lib/viz'
import { downloadText, fileStamp } from '../lib/browser'
import { SPARK_MS } from './PointStats'
import { ToolButton } from './ui/icon-button'
import { Panel, PanelHeader } from './ui/panel'
import { AlarmPill, PointFlags, QualityPill } from './ui/status'

interface PointTableProps {
  points: DataPoint[]
  samples: Record<string, Sample[]>
  now: number
  onOpen: (tag: string) => void
  onRemove: (tag: string) => void
}

type Column = 'name' | 'place' | 'value' | 'state' | 'updated'

const COLUMNS: { id: Column; label: string; right?: boolean }[] = [
  { id: 'name', label: 'Point' },
  { id: 'place', label: 'Station and bay' },
  { id: 'value', label: 'Value', right: true },
  { id: 'state', label: 'State' },
  { id: 'updated', label: 'Updated', right: true },
]

const ALARM_ORDER = { none: 0, warning: 2, critical: 4 }
const severity = (point: DataPoint) =>
  ALARM_ORDER[alarmInfo(point)?.tone ?? 'none'] + (isGood(point.quality) ? 0 : 1)

const SORT_KEY: Record<Column, (point: DataPoint) => string | number> = {
  name: (point) => pointTitle(point, point.name),
  place: pointPlace,
  value: (point) => (pointKind(point) === 'text' ? point.valueString : point.value),
  state: severity,
  updated: (point) => point.timestamp?.getTime() ?? 0,
}

function compare(a: string | number, b: string | number): number {
  if (typeof a === 'number' && typeof b === 'number')
    // Values that are not numbers go last.
    return Number.isNaN(a) ? 1 : Number.isNaN(b) ? -1 : a - b
  return String(a).localeCompare(String(b), undefined, { numeric: true })
}

export function PointTable({ points, samples, now, onOpen, onRemove }: PointTableProps) {
  const [sort, setSort] = useState<{ column: Column; down: boolean } | null>(null)

  const rows = useMemo(() => {
    if (!sort) return points
    const key = SORT_KEY[sort.column]
    return [...points].sort((a, b) => compare(key(a), key(b)) * (sort.down ? -1 : 1))
  }, [points, sort])

  const exportCsv = () =>
    downloadText(
      `points-${fileStamp()}.csv`,
      toCsv([
        ['Tag', 'Description', 'Station', 'Bay', 'Value', 'Text', 'Unit', 'Quality', 'Alarm', 'Updated'],
        ...rows.map((point) => [
          point.name,
          point.description,
          point.group1,
          point.group2,
          pointKind(point) === 'text' ? null : point.value,
          formatReading(point),
          point.unit,
          qualityInfo(point.quality).label,
          alarmInfo(point)?.label,
          point.timestamp?.toISOString(),
        ]),
      ])
    )

  return (
    <Panel>
      <PanelHeader title="Selected points">
        <ToolButton onClick={exportCsv}>
          <DownloadIcon aria-hidden /> CSV
        </ToolButton>
      </PanelHeader>
      <div className="relative overflow-x-auto">
        <table className="w-full text-xs">
          <thead className="text-ink-3">
            <tr className="border-b border-hairline">
              {COLUMNS.map((column) => {
                const active = sort?.column === column.id
                return (
                  <th
                    key={column.id}
                    scope="col"
                    aria-sort={
                      active ?
                        sort.down ? 'descending'
                        : 'ascending'
                      : 'none'
                    }
                    className={`px-3 py-2 font-medium ${column.right ? 'text-right' : 'text-left'}`}
                  >
                    <button
                      type="button"
                      className="whitespace-nowrap hover:text-ink-1"
                      onClick={() =>
                        setSort(
                          !active ? { column: column.id, down: column.id === 'state' }
                          : sort.down === (column.id === 'state') ?
                            { column: column.id, down: !sort.down }
                          : null
                        )
                      }
                    >
                      {column.label} {active && (sort.down ? '▼' : '▲')}
                    </button>
                  </th>
                )
              })}
              <th scope="col" className="px-3 py-2 text-right font-medium">Min 1 h</th>
              <th scope="col" className="px-3 py-2 text-right font-medium">Max 1 h</th>
              <th scope="col" className="px-3 py-2 text-left font-medium">Limits</th>
              <th scope="col"><span className="sr-only">Remove</span></th>
            </tr>
          </thead>
          <tbody>
            {rows.map((point) => {
              const stats =
                pointKind(point) === 'analog' ?
                  seriesStats(samples[point.name] ?? [], now - SPARK_MS, now)
                : null
              const good = isGood(point.quality)
              return (
                <tr key={point.name} className="border-b border-hairline last:border-0 hover:bg-surface-2">
                  <td className="max-w-[340px] px-3 py-1.5">
                    <button
                      type="button"
                      onClick={() => onOpen(point.name)}
                      title={point.description}
                      className="block max-w-full text-left"
                    >
                      <span className="block truncate font-medium text-ink-1 hover:underline">
                        {pointTitle(point, point.name)}
                      </span>
                      <span className="block truncate text-[11px] text-ink-3">{point.name}</span>
                    </button>
                  </td>
                  <td className="px-3 py-1.5 text-ink-2">{pointPlace(point)}</td>
                  <td
                    className={`whitespace-nowrap px-3 py-1.5 text-right text-sm font-medium tabular-nums ${good ? 'text-ink-1' : 'text-ink-3 line-through'}`}
                  >
                    {formatReading(point)}{' '}
                    {pointKind(point) === 'analog' && (
                      <span className="text-xs font-normal text-ink-3">{point.unit}</span>
                    )}
                  </td>
                  <td className="px-3 py-1.5">
                    <span className="flex flex-wrap items-center gap-2">
                      <QualityPill quality={point.quality} />
                      <AlarmPill point={point} />
                      <PointFlags point={point} />
                    </span>
                  </td>
                  <td
                    className="whitespace-nowrap px-3 py-1.5 text-right tabular-nums text-ink-2"
                    title={point.timestamp?.toLocaleString()}
                  >
                    {point.timestamp ? `${formatAge(point.timestamp, now)} ago` : 'never'}
                  </td>
                  <td className="px-3 py-1.5 text-right tabular-nums text-ink-2">
                    {stats ? formatValue(stats.min) : ''}
                  </td>
                  <td className="px-3 py-1.5 text-right tabular-nums text-ink-2">
                    {stats ? formatValue(stats.max) : ''}
                  </td>
                  <td className="whitespace-nowrap px-3 py-1.5 tabular-nums text-ink-2">
                    {pointLimits(point)
                      .map((limit) => `${limit.label} ${formatValue(limit.value)}`)
                      .join(', ')}
                  </td>
                  <td className="px-2 py-1.5">
                    <button
                      type="button"
                      onClick={() => onRemove(point.name)}
                      aria-label={`Remove ${point.name}`}
                      title="Remove"
                      className="grid h-6 w-6 place-items-center rounded text-ink-3 hover:text-ink-1"
                    >
                      <Cross2Icon className="h-3.5 w-3.5" />
                    </button>
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
    </Panel>
  )
}
