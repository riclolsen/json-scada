import {
  CheckCircledIcon,
  CrossCircledIcon,
  EnterFullScreenIcon,
  HamburgerMenuIcon,
  MoonIcon,
  PauseIcon,
  PlayIcon,
  ReloadIcon,
  SunIcon,
  UpdateIcon,
} from '@radix-ui/react-icons'
import type { FeedStatus } from '../hooks/useRealtimePoints'
import { formatClock } from '../lib/viz'
import { FIELD, ToolButton } from './ui/icon-button'

const FEED: Record<FeedStatus, [string, string, typeof CheckCircledIcon]> = {
  idle: ['No tags', 'text-ink-3', UpdateIcon],
  connecting: ['Connecting', 'text-ink-3', UpdateIcon],
  live: ['Live', 'text-status-good-ink', CheckCircledIcon],
  paused: ['Paused', 'text-status-warning-ink', PauseIcon],
  error: ['Not updating', 'text-status-critical-ink', CrossCircledIcon],
}

export const POLL_INTERVALS = [1000, 2000, 5000, 10_000]

interface DashboardHeaderProps {
  status: FeedStatus
  lastUpdate: Date | null
  intervalMs: number
  onInterval: (ms: number) => void
  paused: boolean
  onPause: (paused: boolean) => void
  light: boolean
  onLight: (light: boolean) => void
  onRefresh: () => void
  onToggleSidebar: () => void
}

export function DashboardHeader(props: DashboardHeaderProps) {
  const { status, lastUpdate, intervalMs, paused, light } = props
  const [label, style, Icon] = FEED[status]

  return (
    <header className="flex flex-wrap items-center gap-x-3 gap-y-2 border-b border-hairline bg-surface-1 px-4 py-2.5">
      <ToolButton onClick={props.onToggleSidebar} aria-label="Pick tags" className="lg:hidden">
        <HamburgerMenuIcon className="h-4 w-4" />
        Tags
      </ToolButton>

      <h1 className="min-w-0 flex-1 truncate text-base font-semibold text-ink-1">
        Real-time data visualization
      </h1>

      <div className="flex flex-wrap items-center gap-2">
        <span
          role="status"
          className={`inline-flex items-center gap-1.5 text-xs font-medium ${style}`}
        >
          <Icon className="h-3.5 w-3.5" aria-hidden />
          {label}
        </span>
        <span className="mr-1 text-xs tabular-nums text-ink-3" title="Last successful read">
          {formatClock(lastUpdate)}
        </span>
        <select
          aria-label="Refresh interval"
          title="Refresh interval"
          value={intervalMs}
          onChange={(event) => props.onInterval(Number(event.target.value))}
          className={FIELD}
        >
          {POLL_INTERVALS.map((ms) => (
            <option key={ms} value={ms}>
              every {ms / 1000} s
            </option>
          ))}
        </select>
        <ToolButton
          pressed={paused}
          onClick={() => props.onPause(!paused)}
          aria-label="Pause"
          title={paused ? 'Resume the updates' : 'Pause the updates'}
        >
          {paused ? <PlayIcon /> : <PauseIcon />}
        </ToolButton>
        <ToolButton onClick={props.onRefresh} aria-label="Refresh" title="Read everything again">
          <ReloadIcon />
        </ToolButton>
        <ToolButton
          onClick={() => props.onLight(!light)}
          aria-label={light ? 'Dark theme' : 'Light theme'}
          title={light ? 'Dark theme' : 'Light theme'}
        >
          {light ? <MoonIcon /> : <SunIcon />}
        </ToolButton>
        <ToolButton
          onClick={() => {
            if (document.fullscreenElement) document.exitFullscreen()
            else document.documentElement.requestFullscreen?.().catch(() => {})
          }}
          aria-label="Full screen"
          title="Full screen"
          className="hidden sm:inline-flex"
        >
          <EnterFullScreenIcon />
        </ToolButton>
      </div>
    </header>
  )
}
