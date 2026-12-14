import { useEffect, useRef, useState } from 'react'
import { CHALLENGE_EVENT, SESSION_EVENT } from './api.js'
import { L } from './i18n.js'
import { getTheme } from './theme.js'

// Turnstile challenge shown when the API answers 401 {challenge:true}.
// The script is only loaded when the server has the gate enabled.
let scriptPromise
function loadTurnstile() {
  scriptPromise ||= new Promise((resolve, reject) => {
    const s = document.createElement('script')
    s.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'
    s.async = true
    s.onload = () => resolve(window.turnstile)
    s.onerror = reject
    document.head.appendChild(s)
  })
  return scriptPromise
}

export default function Gate() {
  const [need, setNeed] = useState(false)
  const [error, setError] = useState('')
  const box = useRef(null)

  useEffect(() => {
    const on = () => setNeed(true)
    window.addEventListener(CHALLENGE_EVENT, on)
    return () => window.removeEventListener(CHALLENGE_EVENT, on)
  }, [])

  useEffect(() => {
    if (!need) return
    let id
    let cancelled = false
    ;(async () => {
      try {
        const cfg = await fetch('/api/config').then((r) => r.json())
        if (!cfg.turnstile) { setNeed(false); return }
        const ts = await loadTurnstile()
        if (cancelled || !box.current) return
        id = ts.render(box.current, {
          sitekey: cfg.siteKey,
          theme: getTheme(),
          callback: async (token) => {
            const r = await fetch('/api/session', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ token }) })
            if (r.ok) {
              setNeed(false)
              window.dispatchEvent(new Event(SESSION_EVENT))
            } else {
              setError(L('验证失败，请重试', 'Verification failed, please try again'))
              ts.reset(id)
            }
          },
        })
      } catch {
        setError(L('无法加载人机验证，请检查网络后刷新页面', 'Could not load the human check. Check your network and reload the page.'))
      }
    })()
    return () => { cancelled = true; if (id !== undefined) window.turnstile?.remove(id) }
  }, [need])

  if (!need) return null
  return (
    <div className="gate" role="dialog" aria-modal="true" aria-labelledby="gate-title">
      <div className="gate-box">
        <h2 id="gate-title">{L('请完成人机验证', 'Please confirm you are human')}</h2>
        <p className="muted">{L('为保护服务，访问数据前需要通过一次验证，有效期 30 分钟。', 'To protect the service, pass a one-time check before loading data. It lasts 30 minutes.')}</p>
        <div ref={box} className="gate-widget" />
        {error && <p className="gate-err">{error}</p>}
      </div>
    </div>
  )
}
