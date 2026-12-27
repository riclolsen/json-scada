import { useRef, useState } from 'react'
import { BookmarkIcon, Link2Icon, TrashIcon } from '@radix-ui/react-icons'
import { copyText, useStored } from '../lib/browser'
import { FIELD, ToolButton } from './ui/icon-button'

interface SavedView {
  name: string
  tags: string[]
}

const isViews = (value: unknown) =>
  Array.isArray(value) &&
  value.every(
    (view) =>
      typeof view?.name === 'string' &&
      Array.isArray(view.tags) &&
      view.tags.every((tag: unknown) => typeof tag === 'string')
  )

interface SavedViewsProps {
  tags: string[]
  onLoad: (tags: string[]) => void
  /** Address that opens the current tags and tab. */
  link: () => string
}

/** Named tag selections of this browser, and a link to share the current one. */
export function SavedViews({ tags, onLoad, link }: SavedViewsProps) {
  const [views, setViews] = useStored<SavedView[]>('dashboardViews', [], isViews)
  const [name, setName] = useState('')
  const [copied, setCopied] = useState('')
  const menu = useRef<HTMLDetailsElement>(null)

  const save = () => {
    const title = name.trim()
    if (!title || tags.length === 0) return
    setViews(
      [...views.filter((view) => view.name !== title), { name: title, tags }].sort((a, b) =>
        a.name.localeCompare(b.name)
      )
    )
    setName('')
  }

  return (
    <div className="flex items-center gap-2">
      <details
        ref={menu}
        className="relative"
        onKeyDown={(event) => {
          if (event.key === 'Escape' && menu.current) menu.current.open = false
        }}
        onBlur={(event) => {
          if (menu.current && !menu.current.contains(event.relatedTarget) && event.relatedTarget)
            menu.current.open = false
        }}
      >
        <summary className="inline-flex h-8 cursor-pointer list-none items-center gap-1.5 rounded-md border border-hairline px-2 text-xs font-medium text-ink-2 hover:bg-surface-2 hover:text-ink-1">
          <BookmarkIcon aria-hidden /> Saved views
        </summary>
        <div className="absolute -right-24 z-20 sm:right-0 mt-1 w-72 rounded-md border border-hairline bg-surface-1 p-2 shadow-lg">
          {views.length === 0 ?
            <p className="px-1 py-2 text-xs text-ink-3">
              Name the current tags to open them again from here. Views are kept in this browser.
            </p>
          : <ul className="max-h-64 overflow-y-auto">
              {views.map((view) => (
                <li key={view.name} className="flex items-center">
                  <button
                    type="button"
                    onClick={() => {
                      onLoad(view.tags)
                      if (menu.current) menu.current.open = false
                    }}
                    className="flex min-w-0 flex-1 items-center gap-2 rounded px-2 py-1.5 text-left text-xs text-ink-1 hover:bg-surface-2"
                  >
                    <span className="truncate">{view.name}</span>
                    <span className="ml-auto shrink-0 text-ink-3">{view.tags.length} tags</span>
                  </button>
                  <button
                    type="button"
                    aria-label={`Delete view ${view.name}`}
                    title="Delete"
                    onClick={() => setViews(views.filter((other) => other !== view))}
                    className="grid h-7 w-7 place-items-center rounded text-ink-3 hover:bg-surface-2 hover:text-status-critical-ink"
                  >
                    <TrashIcon />
                  </button>
                </li>
              ))}
            </ul>
          }
          <form
            className="mt-2 flex gap-2 border-t border-hairline pt-2"
            onSubmit={(event) => {
              event.preventDefault()
              save()
            }}
          >
            <input
              value={name}
              onChange={(event) => setName(event.target.value)}
              placeholder="Name of the current tags"
              aria-label="View name"
              maxLength={60}
              className={`${FIELD} min-w-0 flex-1`}
            />
            <ToolButton type="submit" disabled={!name.trim() || tags.length === 0}>
              {views.some((view) => view.name === name.trim()) ? 'Replace' : 'Save'}
            </ToolButton>
          </form>
        </div>
      </details>
      <ToolButton
        disabled={tags.length === 0}
        title="Copy a link that opens these tags"
        onClick={async () => {
          setCopied((await copyText(link())) ? 'Copied' : 'Copy failed')
          window.setTimeout(() => setCopied(''), 2000)
        }}
      >
        <Link2Icon aria-hidden /> <span aria-live="polite">{copied || 'Copy link'}</span>
      </ToolButton>
    </div>
  )
}
