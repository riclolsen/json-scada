import { useCallback, useState } from 'react'

function readStored<T>(key: string, fallback: T, valid: (value: unknown) => boolean): T {
  try {
    const stored = localStorage.getItem(key)
    const value: unknown = stored === null ? undefined : JSON.parse(stored)
    return valid(value) ? (value as T) : fallback
  } catch {
    return fallback
  }
}

/** State kept in this browser. A stored value that is not valid is ignored. */
export function useStored<T>(
  key: string,
  fallback: T,
  valid: (value: unknown) => boolean
): [T, (value: T) => void] {
  const [value, setValue] = useState<T>(() => readStored(key, fallback, valid))
  const store = useCallback(
    (next: T) => {
      setValue(next)
      try {
        localStorage.setItem(key, JSON.stringify(next))
      } catch {
        // Private mode or a full storage must not take the dashboard down.
      }
    },
    [key]
  )
  return [value, store]
}

export function downloadText(name: string, text: string) {
  // The byte order mark makes spreadsheets read the file as UTF-8.
  const url = URL.createObjectURL(new Blob(['\uFEFF', text], { type: 'text/csv;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 10_000)
}

/** File name part with the local date and time: 20260131-0905. */
export function fileStamp(date = new Date()): string {
  const two = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}${two(date.getMonth() + 1)}${two(date.getDate())}-${two(date.getHours())}${two(date.getMinutes())}`
}

/** The clipboard API needs HTTPS; plain HTTP pages use the older way. */
export async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    const area = document.createElement('textarea')
    area.value = text
    area.style.position = 'fixed'
    area.style.opacity = '0'
    document.body.append(area)
    area.select()
    const done = document.execCommand('copy')
    area.remove()
    return done
  }
}
