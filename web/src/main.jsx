import React, { useState } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import App from './App.jsx'
import './styles.css'
import { applyDocument, getLang, setLang } from './i18n.js'
import { initTheme } from './theme.js'

applyDocument()
initTheme()

// Root re-mounts App when the language changes so every label is re-rendered.
function Root() {
  const [lang, set] = useState(getLang())
  return <App key={lang} onLang={(v) => { setLang(v); set(v) }} />
}

createRoot(document.getElementById('root')).render(
  <React.StrictMode>
    <BrowserRouter>
      <Root />
    </BrowserRouter>
  </React.StrictMode>,
)
