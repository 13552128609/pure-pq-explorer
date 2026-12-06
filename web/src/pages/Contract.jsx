import { useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { Interface, parseEther } from 'ethers'
import { useAPI } from '../api.js'
import { Status } from '../ui.jsx'

// Contract tab of the address page: verified source, ABI, read and write.
// Reads go through the explorer (eth_call); writes are signed by the PQ wallet
// browser extension (window.pqchain, SLH-DSA) — the explorer never sees keys.

function argValue(type, raw) {
  const v = raw.trim()
  if (type.endsWith(']') || type.startsWith('tuple')) return JSON.parse(v)
  if (type === 'bool') return v === 'true' || v === '1'
  return v
}

function Fn({ fn, iface, address, mode, wallet }) {
  const [args, setArgs] = useState(fn.inputs.map(() => ''))
  const [value, setValue] = useState('')
  const [out, setOut] = useState(null)
  const [busy, setBusy] = useState(false)
  const run = async (e) => {
    e.preventDefault()
    setBusy(true)
    setOut(null)
    try {
      const data = iface.encodeFunctionData(fn, fn.inputs.map((p, i) => argValue(p.type, args[i])))
      if (mode === 'read') {
        const r = await fetch(`/api/contracts/${address}/call`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ data }) }).then((x) => x.json())
        if (r.error) throw new Error(r.error)
        const dec = iface.decodeFunctionResult(fn, r.result)
        setOut({ ok: fn.outputs.map((o, i) => `${o.name || `[${i}]`} (${o.type}): ${String(dec[i])}`).join('\n') || '(无返回值)' })
      } else if (!wallet) {
        setOut({ calldata: data })
      } else {
        const [from] = await wallet.request({ method: 'eth_requestAccounts' })
        const tx = { from, to: address, data }
        if (fn.stateMutability === 'payable' && value) tx.value = '0x' + parseEther(value.trim()).toString(16)
        const hash = await wallet.request({ method: 'eth_sendTransaction', params: [tx] })
        setOut({ hash })
      }
    } catch (err) {
      setOut({ err: err?.shortMessage || err?.message || String(err) })
    } finally {
      setBusy(false)
    }
  }
  return (
    <form className="fn" onSubmit={run}>
      <div className="fn-name mono">{fn.name}<span className="muted">({fn.inputs.map((p) => `${p.type} ${p.name}`).join(', ')})</span>{fn.outputs?.length ? <span className="muted"> → {fn.outputs.map((o) => o.type).join(', ')}</span> : null}</div>
      {fn.inputs.map((p, i) => (
        <input key={i} className="fn-in mono" placeholder={`${p.name || `arg${i}`} (${p.type})`} value={args[i]}
          onChange={(e) => setArgs(args.map((a, j) => (j === i ? e.target.value : a)))} />
      ))}
      {mode === 'write' && fn.stateMutability === 'payable' && <input className="fn-in mono" placeholder="附带 PQC 数量" value={value} onChange={(e) => setValue(e.target.value)} />}
      <button type="submit" disabled={busy}>{busy ? '…' : mode === 'read' ? '查询' : wallet ? '用 PQ 钱包签名发送' : '生成调用数据'}</button>
      {out?.ok && <pre className="fn-out">{out.ok}</pre>}
      {out?.err && <pre className="fn-out bad">{out.err}</pre>}
      {out?.calldata && <pre className="fn-out">未检测到 PQ 钱包扩展，调用数据：{'\n'}{out.calldata}</pre>}
      {out?.hash && <div className="fn-out">已发送：<Link to={`/tx/${out.hash}`} className="mono">{out.hash}</Link></div>}
    </form>
  )
}

function Verified({ c, address }) {
  const [view, setView] = useState('read')
  const [file, setFile] = useState(Object.keys(c.sources)[0])
  const iface = useMemo(() => new Interface(c.abi), [c.abi])
  // ethers FunctionFragments (not raw ABI JSON) so encode/decode accept them
  const fns = iface.fragments.filter((x) => x.type === 'function')
  const reads = fns.filter((f) => f.stateMutability === 'view' || f.stateMutability === 'pure')
  const writes = fns.filter((f) => !(f.stateMutability === 'view' || f.stateMutability === 'pure'))
  const wallet = typeof window !== 'undefined' && window.pqchain?.isPQWallet ? window.pqchain : null
  return (
    <div className="pad">
      <p>
        <span className="badge ok">源码已验证{c.match === 'full' ? '（完全匹配）' : '（部分匹配：元数据哈希不同）'}</span>{' '}
        <b>{c.name}</b> <span className="muted">· {c.compiler} · 优化 {c.optimizer?.enabled ? `开（${c.optimizer.runs} 次）` : '关'} · EVM {c.evmVersion}</span>
      </p>
      <div className="seg">
        {[['read', `读取（${reads.length}）`], ['write', `写入（${writes.length}）`], ['code', '源码'], ['abi', 'ABI']].map(([k, l]) => (
          <button key={k} type="button" className={view === k ? 'on' : ''} onClick={() => setView(k)}>{l}</button>
        ))}
      </div>
      {view === 'read' && reads.map((f) => <Fn key={f.format()} fn={f} iface={iface} address={address} mode="read" />)}
      {view === 'write' && (
        <>
          <p className="muted small">{wallet ? '已检测到 PQ 钱包扩展：交易由扩展用 SLH-DSA 签名，浏览器不接触私钥。' : '未检测到 PQ 钱包扩展（window.pqchain）。可以生成调用数据，用其他 PQ 钱包发送。'}</p>
          {writes.map((f) => <Fn key={f.format()} fn={f} iface={iface} address={address} mode="write" wallet={wallet} />)}
        </>
      )}
      {view === 'code' && (
        <>
          {Object.keys(c.sources).length > 1 && (
            <select value={file} onChange={(e) => setFile(e.target.value)} className="fn-in">{Object.keys(c.sources).map((f) => <option key={f}>{f}</option>)}</select>
          )}
          <pre className="hex code">{c.sources[file]}</pre>
        </>
      )}
      {view === 'abi' && <pre className="hex code">{JSON.stringify(c.abi, null, 2)}</pre>}
    </div>
  )
}

function VerifyForm({ address, onDone }) {
  const [name, setName] = useState('')
  const [files, setFiles] = useState({ 'Contract.sol': '' })
  const [opt, setOpt] = useState(true)
  const [runs, setRuns] = useState(200)
  const [evm, setEvm] = useState('cancun')
  const [msg, setMsg] = useState(null)
  const [busy, setBusy] = useState(false)
  const upload = async (e) => {
    const list = Array.from(e.target.files || [])
    const next = {}
    for (const f of list) next[f.name] = await f.text()
    if (list.length) setFiles(next)
  }
  const submit = async (e) => {
    e.preventDefault()
    setBusy(true)
    setMsg(null)
    try {
      const r = await fetch(`/api/contracts/${address}/verify`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ sources: files, contract: name.trim(), optimizer: { enabled: opt, runs: Number(runs) }, evmVersion: evm }),
      })
      const b = await r.json()
      if (r.ok) { setMsg({ ok: `验证成功（${b.match === 'full' ? '完全匹配' : '部分匹配'}）` }); onDone() }
      else setMsg({ err: `${b.error}${b.detail ? '\n' + b.detail : ''}` })
    } catch (err) {
      setMsg({ err: String(err) })
    } finally {
      setBusy(false)
    }
  }
  const single = Object.keys(files).length === 1
  return (
    <form className="pad verify" onSubmit={submit}>
      <p className="muted">合约源码尚未验证。提交源码和编译设置，浏览器用 solc 0.8.28 编译并与链上代码逐字节比对（忽略构造时写入的 immutable 值）。</p>
      <label>合约名 <input className="fn-in mono" required value={name} onChange={(e) => setName(e.target.value)} placeholder="例如 PQToken，或 File.sol:PQToken" /></label>
      <div className="row">
        <label><input type="checkbox" checked={opt} onChange={(e) => setOpt(e.target.checked)} /> 优化器</label>
        <label>runs <input className="fn-in sm" type="number" min="1" value={runs} onChange={(e) => setRuns(e.target.value)} /></label>
        <label>EVM <select className="fn-in sm" value={evm} onChange={(e) => setEvm(e.target.value)}>{['cancun', 'shanghai', 'paris', 'london'].map((v) => <option key={v}>{v}</option>)}</select></label>
        <label>上传 .sol 文件（可多选，含所有 import） <input type="file" accept=".sol" multiple onChange={upload} /></label>
      </div>
      {single
        ? <textarea className="src mono" required value={Object.values(files)[0]} onChange={(e) => setFiles({ [Object.keys(files)[0]]: e.target.value })} placeholder="// SPDX-License-Identifier: MIT&#10;pragma solidity 0.8.28;&#10;..." />
        : <p className="muted">已选择 {Object.keys(files).length} 个文件：{Object.keys(files).join('、')}</p>}
      <button type="submit" disabled={busy}>{busy ? '编译比对中…' : '验证并发布源码'}</button>
      {msg?.ok && <p className="badge ok">{msg.ok}</p>}
      {msg?.err && <pre className="fn-out bad">{msg.err}</pre>}
    </form>
  )
}

export default function Contract({ address }) {
  const [rev, setRev] = useState(0)
  const st = useAPI(`/api/contracts/${address}?r=${rev}`)
  if (st.loading) return <Status state={st} what="合约" />
  if (st.data) return <Verified c={st.data} address={address} />
  return <VerifyForm address={address} onDone={() => setRev(rev + 1)} />
}
