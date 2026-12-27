import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { Cross2Icon, LayersIcon } from '@radix-ui/react-icons'
import { StationList } from './StationList'
import { DashboardHeader, POLL_INTERVALS } from './DashboardHeader'
import { SavedViews } from './SavedViews'
import { PointStats } from './PointStats'
import { UnitBars } from './UnitBars'
import { Gauges } from './Gauges'
import { PointTable } from './PointTable'
import { TrendsView } from './TrendsView'
import { AlarmsView } from './AlarmsView'
import { PointDetails } from './PointDetails'
import { Panel } from './ui/panel'
import { Segmented } from './ui/segmented'
import { EmptyState } from './ui/empty-state'
import { ToolButton } from './ui/icon-button'
import { useRealtimePoints } from '../hooks/useRealtimePoints'
import { useHistoricalData } from '../hooks/useHistoricalData'
import { useStored } from '../lib/browser'
import { appendLive, type Sample } from '../lib/series'
import { alarmInfo, assignSlots, formatClock, isGood } from '../lib/viz'

/** Every tag costs one historian read per view: a wall of tiles is not read. */
const MAX_TAGS = 60

const VIEWS = [
  { value: 'overview' as const, label: 'Overview' },
  { value: 'trends' as const, label: 'Trends' },
  { value: 'gauges' as const, label: 'Gauges' },
  { value: 'table' as const, label: 'Table' },
  { value: 'alarms' as const, label: 'Alarms' },
]
type View = (typeof VIEWS)[number]['value']

const isView = (value: unknown) => VIEWS.some((view) => view.value === value)
const isTags = (value: unknown) =>
  Array.isArray(value) && value.every((tag) => typeof tag === 'string')

const unique = (tags: string[]) => [...new Set(tags.filter(Boolean))].slice(0, MAX_TAGS)

/** Tags and tab of a shared link: ?tag=A&tag=B&view=trends */
function readLink() {
  const params = new URLSearchParams(window.location.search)
  const view = params.get('view')
  return { tags: unique(params.getAll('tag')), view: isView(view) ? (view as View) : null }
}

export function DataVisualization() {
  const [link] = useState(readLink)
  const [storedTags, storeTags] = useStored<string[]>('selectedGraphPoints', [], isTags)
  const [slots, storeSlots] = useStored<Record<string, number>>(
    'dashboardColors',
    {},
    (value) => typeof value === 'object' && value !== null && !Array.isArray(value)
  )
  const [storedView, storeView] = useStored<View>('dashboardView', 'overview', isView)
  const [intervalMs, setIntervalMs] = useStored('dashboardInterval', 2000, (value) =>
    POLL_INTERVALS.includes(value as number)
  )
  const [theme, setTheme] = useStored<'dark' | 'light'>(
    'dashboardTheme',
    'dark',
    (value) => value === 'dark' || value === 'light'
  )
  // A link shows its tags without replacing the ones kept in this browser,
  // until something is changed here.
  const [linked, setLinked] = useState(link.tags.length > 0 ? link.tags : null)
  const [linkedView, setLinkedView] = useState(link.view)
  const [paused, setPaused] = useState(false)
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const [details, setDetails] = useState<string | null>(null)
  const [notice, setNotice] = useState('')

  const tags = useMemo(() => linked ?? unique(storedTags), [linked, storedTags])
  const view = linkedView ?? storedView
  const colors = useMemo(() => assignSlots(tags, slots), [tags, slots])

  useEffect(() => {
    document.documentElement.classList.toggle('light', theme === 'light')
  }, [theme])

  const setTags = useCallback(
    (next: string[]) => {
      const kept = unique(next)
      setNotice(
        new Set(next).size > MAX_TAGS ?
          `The dashboard holds ${MAX_TAGS} tags at most. Remove some to add others.`
        : ''
      )
      setLinked(null)
      storeTags(kept)
      storeSlots(assignSlots(kept, colors))
      if (window.location.search) window.history.replaceState(null, '', window.location.pathname)
    },
    [colors, storeTags, storeSlots]
  )

  const toggle = useCallback(
    (names: string[]) =>
      setTags(
        names.every((name) => tags.includes(name)) ?
          tags.filter((tag) => !names.includes(tag))
        : [...tags, ...names]
      ),
    [tags, setTags]
  )
  const remove = useCallback((tag: string) => setTags(tags.filter((t) => t !== tag)), [tags, setTags])

  const feed = useRealtimePoints(tags, intervalMs, paused)
  const usesHour = view === 'overview' || view === 'gauges' || view === 'table'
  const hour = useHistoricalData(usesHour ? tags : [], { minutes: 60 })
  // Views end at the last read: while the server does not answer, time stops.
  const now = feed.lastUpdate?.getTime() ?? Date.now()

  const samples = useMemo(() => {
    const byTag: Record<string, Sample[]> = {}
    for (const tag of tags)
      byTag[tag] = appendLive(hour.series[tag]?.samples ?? [], feed.trends[tag] ?? [])
    return byTag
  }, [tags, hour.series, feed.trends])

  const shareLink = () => {
    const params = new URLSearchParams(tags.map((tag) => ['tag', tag]))
    params.set('view', view)
    return `${window.location.origin}${window.location.pathname}?${params}`
  }

  const inAlarm = feed.points.filter((point) => alarmInfo(point)).length
  const notGood = feed.points.filter((point) => !isGood(point.quality)).length

  return (
    <div className="flex h-dvh overflow-hidden bg-surface-0">
      {sidebarOpen && (
        <button
          type="button"
          aria-label="Close the tag list"
          onClick={() => setSidebarOpen(false)}
          className="fixed inset-0 z-20 bg-black/60 lg:hidden"
        />
      )}
      <aside
        className={`fixed inset-y-0 left-0 z-30 w-80 max-w-[88vw] border-r border-hairline transition-transform lg:visible lg:static lg:z-auto lg:translate-x-0 ${
          sidebarOpen ? 'translate-x-0' : 'invisible -translate-x-full'
        }`}
      >
        <button
          type="button"
          onClick={() => setSidebarOpen(false)}
          aria-label="Close the tag list"
          className="absolute right-2 top-1.5 z-10 grid h-7 w-7 place-items-center rounded text-ink-3 hover:text-ink-1 lg:hidden"
        >
          <Cross2Icon className="h-4 w-4" />
        </button>
        <StationList selected={tags} onToggle={toggle} liveValues={feed.byName} />
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <DashboardHeader
          status={feed.status}
          lastUpdate={feed.lastUpdate}
          intervalMs={intervalMs}
          onInterval={setIntervalMs}
          paused={paused}
          onPause={setPaused}
          light={theme === 'light'}
          onLight={(light) => setTheme(light ? 'light' : 'dark')}
          onRefresh={() => {
            feed.refresh()
            hour.refresh()
          }}
          onToggleSidebar={() => setSidebarOpen((open) => !open)}
        />

        <div className="flex flex-wrap items-center gap-x-4 gap-y-2 border-b border-hairline bg-surface-1 px-4 py-2">
          <Segmented
            label="View"
            options={VIEWS}
            value={view}
            onChange={(next) => {
              setLinkedView(null)
              storeView(next)
            }}
          />
          {tags.length > 0 && (
            <p className="text-xs tabular-nums text-ink-2">
              {tags.length} {tags.length === 1 ? 'tag' : 'tags'}
              {feed.points.length > 0 && (
                <>
                  {' · '}
                  <span className={inAlarm ? 'font-medium text-status-warning-ink' : ''}>
                    {inAlarm} in alarm
                  </span>
                  {' · '}
                  <span className={notGood ? 'font-medium text-status-critical-ink' : ''}>
                    {notGood} not good
                  </span>
                </>
              )}
            </p>
          )}
          <div className="ml-auto flex items-center gap-2">
            {tags.length > 0 && <ToolButton onClick={() => setTags([])}>Clear</ToolButton>}
            <SavedViews tags={tags} onLoad={setTags} link={shareLink} />
          </div>
        </div>

        <main className="min-h-0 flex-1 space-y-3 overflow-y-auto p-3 sm:p-4">
          {feed.status === 'error' && (
            <Banner critical>
              The server does not answer, or your session ended.{' '}
              {feed.lastUpdate && `The values below are from ${formatClock(feed.lastUpdate)}. `}
              <a href="/" className="underline">
                Sign in again
              </a>{' '}
              if this does not clear.
            </Banner>
          )}
          {notice && <Banner onClose={() => setNotice('')}>{notice}</Banner>}
          {linked && (
            <Banner
              onClose={() => setTags(linked)}
              action="Keep these tags"
              dismiss={() => {
                setLinked(null)
                window.history.replaceState(null, '', window.location.pathname)
              }}
            >
              You are looking at shared tags. Your own selection is still saved.
            </Banner>
          )}
          {feed.missing.length > 0 && (
            <Banner
              onClose={() => setTags(tags.filter((tag) => !feed.missing.includes(tag)))}
              action="Remove"
            >
              Not found, or you may not see them: {feed.missing.join(', ')}
            </Banner>
          )}

          {view === 'alarms' ?
            <AlarmsView
              selected={tags}
              paused={paused}
              onAdd={(tag) => setTags([...tags, tag])}
              onOpen={setDetails}
            />
          : tags.length === 0 ?
            <Panel>
              <EmptyState
                icon={<LayersIcon className="h-6 w-6" />}
                title="Pick tags to start"
                hint="Open a station in the list, or search for a tag. The Alarms tab shows what is abnormal now. Your selection is remembered in this browser."
              />
            </Panel>
          : feed.points.length === 0 ?
            <Panel>
              <EmptyState
                title={feed.status === 'connecting' ? 'Reading the values' : 'No values to show'}
              />
            </Panel>
          : <div className={feed.status === 'error' ? 'opacity-60' : ''}>
              {view === 'overview' && (
                <div className="space-y-3">
                  <PointStats
                    points={feed.points}
                    samples={samples}
                    now={now}
                    onOpen={setDetails}
                    onRemove={remove}
                  />
                  <UnitBars points={feed.points} onOpen={setDetails} />
                </div>
              )}
              {view === 'trends' && (
                <TrendsView tags={tags} feed={feed} slots={colors} now={now} onOpen={setDetails} />
              )}
              {view === 'gauges' && (
                <Gauges points={feed.points} samples={samples} onOpen={setDetails} />
              )}
              {view === 'table' && (
                <PointTable
                  points={feed.points}
                  samples={samples}
                  now={now}
                  onOpen={setDetails}
                  onRemove={remove}
                />
              )}
            </div>
          }
        </main>
      </div>

      {details !== null && (
        <PointDetails
          key={details}
          tag={details}
          feed={feed}
          slots={colors}
          selected={tags.includes(details)}
          onToggle={(tag) => toggle([tag])}
          onClose={() => setDetails(null)}
        />
      )}
    </div>
  )
}

function Banner({
  children,
  critical,
  action,
  onClose,
  dismiss,
}: {
  children: ReactNode
  critical?: boolean
  action?: string
  onClose?: () => void
  dismiss?: () => void
}) {
  return (
    <div
      role={critical ? 'alert' : 'status'}
      className={`flex flex-wrap items-center gap-2 rounded-lg border bg-surface-1 px-4 py-2 text-xs text-ink-1 ${
        critical ? 'border-status-critical' : 'border-hairline'
      }`}
    >
      <p className="min-w-0 flex-1 break-words">{children}</p>
      {onClose && <ToolButton onClick={onClose}>{action ?? 'Close'}</ToolButton>}
      {dismiss && <ToolButton onClick={dismiss}>Back to mine</ToolButton>}
    </div>
  )
}
