import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react'

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message)
  }
}

// Every change bumps this, and every open screen fetches again: one person, small data, always right.
let version = 0
const listeners = new Set<() => void>()
export function changed() {
  version++
  listeners.forEach((l) => l())
}
const subscribe = (l: () => void) => {
  listeners.add(l)
  return () => listeners.delete(l)
}

let onSignedOut: () => void = () => {}
export function whenSignedOut(f: () => void) {
  onSignedOut = f
}

export async function api<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {}
  if (method !== 'GET') headers['X-Callback'] = '1'
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  let res: Response
  try {
    res = await fetch(path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body), credentials: 'same-origin' })
  } catch {
    throw new ApiError(0, 'Can’t reach Callback. Check your connection.')
  }
  const text = await res.text()
  const data = text ? safeJSON(text) : null
  if (!res.ok) {
    if (res.status === 401 && !path.startsWith('/api/auth/')) onSignedOut()
    const said = data && typeof data === 'object' && 'error' in data ? String((data as { error: unknown }).error) : ''
    throw new ApiError(res.status, said || `Something went wrong (${res.status}).`)
  }
  return data as T
}

function safeJSON(t: string): unknown {
  try {
    return JSON.parse(t)
  } catch {
    return null
  }
}

export const get = <T,>(p: string) => api<T>('GET', p)
export async function send<T>(method: string, p: string, body?: unknown): Promise<T> {
  const out = await api<T>(method, p, body)
  changed()
  return out
}

/** Data for a screen. Keeps showing the last answer while it fetches again (no flash). */
export function useData<T>(path: string | null) {
  const v = useSyncExternalStore(subscribe, () => version)
  const [data, setData] = useState<T | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const seq = useRef(0)
  const load = useCallback(() => {
    if (!path) return
    const n = ++seq.current
    setLoading(true)
    get<T>(path)
      .then((d) => {
        if (n === seq.current) {
          setData(d)
          setError(null)
        }
      })
      .catch((e: ApiError) => n === seq.current && setError(e.message))
      .finally(() => n === seq.current && setLoading(false))
  }, [path])
  useEffect(load, [load, v])
  return { data, error, loading, reload: load }
}
