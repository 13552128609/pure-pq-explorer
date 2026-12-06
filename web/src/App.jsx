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
      setMsg('没有找到匹配的区块、交易或地址')
    }
  }
  return (
    <form className="search" onSubmit={submit} role="search">
      <input value={q} onChange={(e) => { setQ(e.target.value); setMsg('') }}
        placeholder="区块号 / 交易哈希 / 区块哈希 / 地址" aria-label="搜索" spellCheck="false" />
      <button type="submit">搜索</button>
      {msg && <div className="search-msg" role="status">{msg}</div>}
    </form>
  )
}

export default function App() {
  return (
    <>
      <header className="top">
        <div className="wrap top-inner">
          <Link to="/" className="brand"><span className="logo">PQ</span>PQ-Chain 浏览器</Link>
          <nav>
            <NavLink to="/" end>首页</NavLink>
            <NavLink to="/blocks">区块</NavLink>
            <NavLink to="/txs">交易</NavLink>
            <NavLink to="/tokens">代币</NavLink>
            <NavLink to="/validators">验证者</NavLink>
            <NavLink to="/charts">统计</NavLink>
          </nav>
          <Search />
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
          <Route path="/charts" element={<Suspense fallback={<div className="loading">加载中…</div>}><Charts /></Suspense>} />
          <Route path="*" element={<Empty title="页面不存在" />} />
        </Routes>
      </main>
      <Gate />
      <footer className="wrap foot">纯抗量子链 · SLH-DSA (FIPS 205) 签名 · BFT 出块即最终确定</footer>
    </>
  )
}
