import type { ButtonHTMLAttributes } from 'react'
import { cn } from '../../lib/utils'

/** Toolbar button. Icon-only ones need an aria-label. */
export function ToolButton({
  className,
  pressed,
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { pressed?: boolean }) {
  return (
    <button
      type="button"
      aria-pressed={pressed}
      className={cn(
        'inline-flex h-8 min-w-8 shrink-0 items-center justify-center gap-1.5 rounded-md border border-hairline px-2 text-xs font-medium text-ink-2 transition-colors hover:bg-surface-2 hover:text-ink-1 disabled:opacity-50',
        pressed && 'border-accent1 bg-accent1/15 text-ink-1',
        className
      )}
      {...props}
    />
  )
}

export const FIELD =
  'h-8 rounded-md border border-hairline bg-surface-2 px-2 text-xs text-ink-1 placeholder:text-ink-3'
