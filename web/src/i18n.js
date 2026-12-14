// Two UI languages: Chinese (zh) and English (en). Strings are written inline
// as L('中文', 'English') so each translation sits next to its use. The choice
// is kept in localStorage; without one, the browser language decides.
// Switching re-mounts the app (see App.jsx), so every L() call re-runs.

const KEY = 'pqx-lang'

function initial() {
  try {
    const v = localStorage.getItem(KEY)
    if (v === 'zh' || v === 'en') return v
  } catch { /* storage disabled */ }
  const nav = (typeof navigator !== 'undefined' && (navigator.languages?.[0] || navigator.language)) || ''
  return nav.toLowerCase().startsWith('zh') ? 'zh' : 'en'
}

let lang = initial()

export const getLang = () => lang
export const isZh = () => lang === 'zh'
export const L = (zh, en) => (lang === 'zh' ? zh : en)
export const locale = () => (lang === 'zh' ? 'zh-CN' : 'en-US')

export function setLang(v) {
  lang = v
  try { localStorage.setItem(KEY, v) } catch { /* storage disabled */ }
  applyDocument()
}

export function applyDocument() {
  document.documentElement.lang = locale()
  document.title = L('PQ-Chain 浏览器', 'PQ-Chain Explorer')
}
