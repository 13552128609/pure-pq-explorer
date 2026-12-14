import { useState } from 'react'
import { Link, NavLink, Route, Routes, useNavigate } from 'react-router-dom'
import { getJSON } from './api.js'
import Home from './pages/Home.jsx'
import Blocks from './pages/Blocks.jsx'
import Block from './pages/Block.jsx'
import Txs from './pages/Txs.jsx'
import Tx from './pages/Tx.jsx'
import Address from './pages/Address.jsx'
import Tokens from './pages/Tokens.jsx'
import Token from './pages/Token.jsx'
import Validators from './pages/Validators.jsx'
import Validator from './pages/Validator.jsx'
import Epoch from './pages/Epoch.jsx'
import Gate from './Gate.jsx'
import { lazy, Suspense } from 'react'

const Charts = lazy(() => import('./pages/Charts.jsx'))
import { Empty } from './ui.jsx'
import { getLang, L } from './i18n.js'
import { setTheme, useTheme } from './theme.js'

function Search() {
  const [q, setQ] = useState('')
  const [msg, setMsg] = useState('')
  const nav = useNavigate()
  const submit = async (e) => {
    e.preventDefault()
    const v = q.trim()
    if (!v) return
    setMsg('')
    try {
      const r = await getJSON(`/api/search?q=${encodeURIComponent(v)}`)
      const path = { block: '/block/', tx: '/tx/', address: '/address/' }[r.type] + r.id
      setQ('')
      nav(path)
    } catch {
      setMsg(L('没有找到匹配的区块、交易或地址', 'No block, transaction or address matches'))
    }
  }
  return (
    <form className="search" onSubmit={submit} role="search">
      <input value={q} onChange={(e) => { setQ(e.target.value); setMsg('') }}
        placeholder={L('区块号 / 交易哈希 / 区块哈希 / 地址', 'Block number / tx hash / block hash / address')} aria-label={L('搜索', 'Search')} spellCheck="false" />
      <button type="submit">{L('搜索', 'Search')}</button>
      {msg && <div className="search-msg" role="status">{msg}</div>}
    </form>
  )
}

function ThemeSwitch() {
  const theme = useTheme()
  const next = theme === 'dark' ? 'light' : 'dark'
  const label = next === 'dark' ? L('切换到黑夜模式', 'Switch to dark mode') : L('切换到白天模式', 'Switch to light mode')
  return <button type="button" className="theme" title={label} aria-label={label} onClick={() => setTheme(next)}>{theme === 'dark' ? '☀' : '☾'}</button>
}

function LangSwitch({ onLang }) {
  const cur = getLang()
  return (
    <div className="lang" role="group" aria-label="Language / 语言">
      {[['zh', '中文'], ['en', 'EN']].map(([k, l]) => (
        <button key={k} type="button" className={cur === k ? 'on' : ''} aria-pressed={cur === k} onClick={() => cur !== k && onLang(k)}>{l}</button>
      ))}
    </div>
  )
}

export default function App({ onLang }) {
  return (
    <>
      <header className="top">
        <div className="wrap top-inner">
          <Link to="/" className="brand"><span className="logo">PQ</span>{L('PQ-Chain 浏览器', 'PQ-Chain Explorer')}</Link>
          <nav>
            <NavLink to="/" end>{L('首页', 'Home')}</NavLink>
            <NavLink to="/blocks">{L('区块', 'Blocks')}</NavLink>
            <NavLink to="/txs">{L('交易', 'Transactions')}</NavLink>
            <NavLink to="/tokens">{L('代币', 'Tokens')}</NavLink>
            <NavLink to="/validators">{L('验证者', 'Validators')}</NavLink>
            <NavLink to="/charts">{L('统计', 'Charts')}</NavLink>
          </nav>
          <Search />
          <LangSwitch onLang={onLang} />
          <ThemeSwitch />
        </div>
      </header>
      <main className="wrap">
        <Routes>
          <Route path="/" element={<Home />} />
          <Route path="/blocks" element={<Blocks />} />
          <Route path="/block/:id" element={<Block />} />
          <Route path="/txs" element={<Txs />} />
          <Route path="/tx/:hash" element={<Tx />} />
          <Route path="/address/:addr" element={<Address />} />
          <Route path="/tokens" element={<Tokens />} />
          <Route path="/token/:addr" element={<Token />} />
          <Route path="/validators" element={<Validators />} />
          <Route path="/validator/:addr" element={<Validator />} />
          <Route path="/epoch/:n" element={<Epoch />} />
          <Route path="/charts" element={<Suspense fallback={<div className="loading">{L('加载中…', 'Loading…')}</div>}><Charts /></Suspense>} />
          <Route path="*" element={<Empty title={L('页面不存在', 'Page not found')} />} />
        </Routes>
      </main>
      <Gate />
      <footer className="wrap foot">{L('纯抗量子链 · SLH-DSA (FIPS 205) 签名 · BFT 出块即最终确定', 'Pure post-quantum chain · SLH-DSA (FIPS 205) signatures · BFT, final on commit')}</footer>
    </>
  )
}
