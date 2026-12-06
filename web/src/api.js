import { useEffect, useState } from 'react'

export class SyncingError extends Error {}
export class NotFoundError extends Error {}

export async function getJSON(path) {
  const r = await fetch(path)
  let body = null
  try { body = await r.json() } catch { /* empty */ }
  if (r.status === 404 && body?.syncing) throw new SyncingError('syncing')
  if (r.status === 404) throw new NotFoundError(body?.error || 'not found')
  if (!r.ok) throw new Error(body?.error || `HTTP ${r.status}`)
  return body
}

// useAPI loads path; refreshes every `refresh` ms if given, and keeps retrying
// while the server says the item is still being indexed.
export function useAPI(path, refresh = 0) {
  const [state, setState] = useState({ data: null, error: null, loading: true })
  useEffect(() => {
    if (!path) return
    let alive = true
    let timer
    setState({ data: null, error: null, loading: true })
    const load = async () => {
      try {
        const data = await getJSON(path)
        if (!alive) return
        setState({ data, error: null, loading: false })
        if (refresh) timer = setTimeout(load, refresh)
      } catch (e) {
        if (!alive) return
        setState((s) => ({ data: s.data, error: e, loading: false }))
        if (e instanceof SyncingError) timer = setTimeout(load, 2000)
        else if (refresh) timer = setTimeout(load, refresh * 2)
      }
    }
    load()
    return () => { alive = false; clearTimeout(timer) }
  }, [path, refresh])
  return state
}
