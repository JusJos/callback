import { useSyncExternalStore } from 'react'
import type { Status } from './types'

// ---- a tiny router: the path is the state

const routeListeners = new Set<() => void>()
window.addEventListener('popstate', () => routeListeners.forEach((l) => l()))

export function go(path: string, replace = false) {
  if (path === location.pathname + location.search) return
  if (replace) history.replaceState(null, '', path)
  else history.pushState(null, '', path)
  routeListeners.forEach((l) => l())
  window.scrollTo(0, 0)
}

export function usePath(): string {
  return useSyncExternalStore(
    (l) => {
      routeListeners.add(l)
      return () => routeListeners.delete(l)
    },
    () => location.pathname + location.search,
  )
}

// ---- words and dates

export const statusWord: Record<string, string> = {
  applied: 'Applied',
  assessment: 'Assessment',
  interview: 'Interview',
  offer: 'Offer',
  rejected: 'Rejected',
  withdrawn: 'Withdrawn',
  update: 'Update',
  ghosted: 'No reply',
}

export const statuses: Status[] = ['applied', 'assessment', 'interview', 'offer', 'rejected', 'withdrawn']

const IN = 'en-IN'
export const tz = 'Asia/Kolkata'

/** "2025-03-04" or an RFC 3339 time → a Date. Plain days are read as midday in India so they never slip a day. */
export function toDate(s: string): Date {
  return /^\d{4}-\d{2}-\d{2}$/.test(s) ? new Date(s + 'T12:00:00+05:30') : new Date(s)
}

export function day(s: string | null | undefined, withYear = false): string {
  if (!s) return ''
  const d = toDate(s)
  const sameYear = d.getFullYear() === new Date().getFullYear()
  return d.toLocaleDateString(IN, { day: 'numeric', month: 'short', ...(withYear || !sameYear ? { year: 'numeric' } : {}), timeZone: tz })
}

export function dayTime(s: string): string {
  const d = toDate(s)
  return d.toLocaleString(IN, { weekday: 'short', day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit', timeZone: tz })
}

export function ago(s: string | null | undefined): string {
  if (!s) return 'never'
  const mins = Math.round((Date.now() - toDate(s).getTime()) / 60000)
  if (mins < 1) return 'just now'
  if (mins < 60) return `${mins} min ago`
  const h = Math.round(mins / 60)
  if (h < 24) return `${h} h ago`
  const d = Math.round(h / 24)
  return d === 1 ? 'yesterday' : `${d} days ago`
}

export function until(s: string): string {
  const days = Math.round((toDate(s).getTime() - Date.now()) / 86400000)
  if (days <= 0) return 'today'
  if (days === 1) return 'tomorrow'
  return `in ${days} days`
}

export const todayISO = () => new Date().toLocaleDateString('en-CA', { timeZone: tz })

export const plural = (n: number, word: string, many = word + 's') => `${n.toLocaleString(IN)} ${n === 1 ? word : many}`

export const pct = (r: number) => `${Math.round(r * 100)}%`

export function tags(kind: string): string[] {
  return kind
    .split(',')
    .map((t) => t.trim())
    .filter(Boolean)
}

export function cx(...c: (string | false | null | undefined)[]) {
  return c.filter(Boolean).join(' ')
}
