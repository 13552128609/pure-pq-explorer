import { useEffect, useState } from 'react'

export class SyncingError extends Error {}
export class NotFoundError extends Error {}
export class ChallengeError extends Error {}

// Fired after a Turnstile session is established, so waiting loaders retry.
export const SESSION_EVENT = 'pqx-session'
export const CHALLENGE_EVENT = 'pqx-challenge'


export async function getJSON(path) {
  const r = await fetch(path)
  let body = null
  try { body = await r.json() } catch { /* empty */ }
  if (r.status === 401 && body?.challenge) {
    window.dispatchEvent(new Event(CHALLENGE_EVENT))
    throw new ChallengeError('challenge')
  }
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
        else if (e instanceof ChallengeError) window.addEventListener(SESSION_EVENT, load, { once: true })
        else if (refresh) timer = setTimeout(load, refresh * 2)
      }
    }
    load()
    return () => { alive = false; clearTimeout(timer); window.removeEventListener(SESSION_EVENT, load) }
  }, [path, refresh])
  return state
}
