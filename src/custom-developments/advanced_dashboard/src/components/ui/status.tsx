import {
  BellIcon,
  CheckCircledIcon,
  CrossCircledIcon,
  ExclamationTriangleIcon,
  QuestionMarkCircledIcon,
} from '@radix-ui/react-icons'
import type { DataPoint } from '../../lib/scadaOpcApi'
import { alarmInfo, qualityInfo, type QualityTone } from '../../lib/viz'
import { cn } from '../../lib/utils'

const ICONS: Record<QualityTone, typeof CheckCircledIcon> = {
  good: CheckCircledIcon,
  warning: ExclamationTriangleIcon,
  critical: CrossCircledIcon,
  unknown: QuestionMarkCircledIcon,
}

const TEXT: Record<QualityTone, string> = {
  good: 'text-status-good-ink',
  warning: 'text-status-warning-ink',
  critical: 'text-status-critical-ink',
  unknown: 'text-ink-3',
}

const PILL = 'inline-flex items-center gap-1 whitespace-nowrap text-xs font-medium'

/** Quality readout: always icon plus label, never colour alone. */
export function QualityPill({ quality }: { quality: number | undefined | null }) {
  const info = qualityInfo(quality)
  const Icon = ICONS[info.tone]
  return (
    <span className={cn(PILL, TEXT[info.tone])} title={`Quality: ${info.label}`}>
      <Icon className="h-3.5 w-3.5 shrink-0" aria-hidden />
      {info.label}
    </span>
  )
}

export function AlarmPill({ point }: { point: DataPoint }) {
  const alarm = alarmInfo(point)
  if (!alarm) return null
  return (
    <span
      className={cn(
        PILL,
        'rounded-full border px-2 py-0.5',
        alarm.tone === 'critical' ?
          'border-status-critical text-status-critical-ink'
        : 'border-status-warning text-status-warning-ink'
      )}
    >
      <BellIcon className="h-3 w-3 shrink-0" aria-hidden />
      {alarm.label}
    </span>
  )
}

/** Conditions that change how far a reading can be trusted. */
export function PointFlags({ point }: { point: DataPoint }) {
  const flags = [
    point.substituted && ['Substituted', 'The value was entered by an operator'],
    point.frozen && ['Frozen', 'The value has not changed for longer than expected'],
    point.alarmDisabled && ['Alarms off', 'Alarms of this point are inhibited'],
    point.annotation && ['Blocked', point.annotation],
  ].filter(Boolean) as [string, string][]
  return flags.map(([label, title]) => (
    <span
      key={label}
      title={title}
      className="whitespace-nowrap rounded border border-hairline px-1.5 py-0.5 text-[11px] text-ink-2"
    >
      {label}
    </span>
  ))
}

/** Dense variant for list rows. */
export function QualityDot({ quality }: { quality: number | undefined | null }) {
  const info = qualityInfo(quality)
  const color = {
    good: 'bg-status-good',
    warning: 'bg-status-warning',
    critical: 'bg-status-critical',
    unknown: 'bg-ink-3',
  }[info.tone]
  return (
    <span
      title={`Quality: ${info.label}`}
      className={cn('inline-block h-2 w-2 shrink-0 rounded-full', color)}
    >
      <span className="sr-only">{info.label}</span>
    </span>
  )
}
