import type { DataPoint } from '../lib/scadaOpcApi'
import {
  formatTick,
  formatValue,
  isGood,
  niceScale,
  pointKind,
  pointLimits,
  pointPlace,
  pointTitle,
} from '../lib/viz'
import { Panel, PanelHeader } from './ui/panel'

/**
 * Bars of the tags that share a unit. Different units never share an axis: a
 * voltage beside a current says nothing about either.
 */
export function UnitBars({
  points,
  onOpen,
}: {
  points: DataPoint[]
  onOpen: (tag: string) => void
}) {
  const groups = new Map<string, DataPoint[]>()
  for (const point of points) {
    // Without a unit there is no telling whether two values can be compared.
    const unit = point.unit?.trim()
    if (pointKind(point) !== 'analog' || !unit) continue
    groups.set(unit, [...(groups.get(unit) ?? []), point])
  }
  // One bar compares nothing: its tile already says it.
  const comparable = [...groups].filter(([, members]) => members.length > 1)
  if (comparable.length === 0) return null

  return (
    <div className="grid gap-3 xl:grid-cols-2">
      {comparable.map(([unit, members]) => (
        <UnitPanel key={unit} unit={unit} points={members} onOpen={onOpen} />
      ))}
    </div>
  )
}

function UnitPanel({
  unit,
  points,
  onOpen,
}: {
  unit: string
  points: DataPoint[]
  onOpen: (tag: string) => void
}) {
  const scale = niceScale(points.map((point) => point.value), 4, true)
  const at = (value: number) => ((value - scale.min) / (scale.max - scale.min)) * 100
  const zero = at(0)

  return (
    <Panel>
      <PanelHeader title={`Compared in ${unit}`} />
      <div className="px-4 py-3">
        <ul>
          {points.map((point) => {
            const good = isGood(point.quality)
            const end = Number.isFinite(point.value) ? at(point.value) : zero
            return (
              <li key={point.name}>
                <button
                  type="button"
                  onClick={() => onOpen(point.name)}
                  title={`${point.description || point.name}${good ? '' : ' (quality not good)'}`}
                  className="grid w-full grid-cols-[minmax(0,2fr)_minmax(0,3fr)_5rem] items-center gap-3 rounded px-1 py-1 text-left hover:bg-surface-2"
                >
                  <span className="min-w-0">
                    <span className="block truncate text-xs text-ink-1">
                      {pointTitle(point, point.name)}
                    </span>
                    <span className="block truncate text-[11px] text-ink-3">
                      {pointPlace(point) || point.name}
                    </span>
                  </span>
                  <span className="relative block h-5">
                    <span
                      className={`absolute top-1 h-3 rounded-xs ${good ? 'bg-accent1' : 'bg-ink-3/60'}`}
                      style={{
                        left: `${Math.min(zero, end)}%`,
                        width: `${Math.abs(end - zero)}%`,
                      }}
                    />
                    <span
                      className="absolute top-0 h-5 w-px bg-ink-3"
                      style={{ left: `${zero}%` }}
                    />
                    {pointLimits(point)
                      .filter((limit) => limit.value >= scale.min && limit.value <= scale.max)
                      .map((limit) => (
                        <span
                          key={limit.label}
                          title={`${limit.label} ${limit.value}`}
                          className={`absolute top-0 h-5 w-0.5 ${limit.tone === 'critical' ? 'bg-status-critical' : 'bg-status-warning'}`}
                          style={{ left: `${at(limit.value)}%` }}
                        />
                      ))}
                  </span>
                  <span
                    className={`text-right text-xs tabular-nums ${good ? 'text-ink-1' : 'text-ink-3 line-through'}`}
                  >
                    {formatValue(point.value)}
                  </span>
                </button>
              </li>
            )
          })}
        </ul>
        <div className="grid grid-cols-[minmax(0,2fr)_minmax(0,3fr)_5rem] gap-3 px-1" aria-hidden>
          <span />
          <span className="relative mt-1 block h-4 border-t border-hairline text-[11px] tabular-nums text-ink-3">
            {scale.ticks.map((tick) => (
              <span
                key={tick}
                className="absolute top-0.5 -translate-x-1/2"
                style={{ left: `${at(tick)}%` }}
              >
                {formatTick(tick, scale.step)}
              </span>
            ))}
          </span>
        </div>
      </div>
    </Panel>
  )
}
