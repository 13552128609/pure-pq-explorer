// Day / night theme. With no saved choice the system setting decides (and is
// followed live); the header toggle saves "light" or "dark" in localStorage
// and sets html[data-theme], which styles.css lets override the system.

import { useEffect, useState } from 'react'

const KEY = 'pqx-theme'
export const THEME_EVENT = 'pqx-theme'
const media = typeof window !== 'undefined' && window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : null

function saved() {
  try {
    const v = localStorage.getItem(KEY)
    return v === 'light' || v === 'dark' ? v : null
  } catch { return null }
}

export const getTheme = () => saved() || (media?.matches ? 'dark' : 'light')

function apply() {
  const v = saved()
  if (v) document.documentElement.dataset.theme = v
  else delete document.documentElement.dataset.theme
  window.dispatchEvent(new Event(THEME_EVENT))
}

export function setTheme(v) {
  try { localStorage.setItem(KEY, v) } catch { /* storage disabled */ }
  apply()
}

export function initTheme() {
  apply()
  media?.addEventListener?.('change', () => { if (!saved()) apply() })
}

// useTheme re-renders the caller when the theme changes.
export function useTheme() {
  const [theme, set] = useState(getTheme())
  useEffect(() => {
    const on = () => set(getTheme())
    window.addEventListener(THEME_EVENT, on)
    return () => window.removeEventListener(THEME_EVENT, on)
  }, [])
  return theme
}
