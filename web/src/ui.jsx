import { Link } from 'react-router-dom'
import { NotFoundError, SyncingError } from './api.js'
import { SYSTEM, short, KIND, formatCoin, formatUnits, ago } from './format.js'

const ZERO = '0x0000000000000000000000000000000000000000'

export function Hash({ value, to, full }) {
  if (!value) return <span className="muted">—</span>
  const text = full ? value : short(value)
  return to ? <Link className="mono" to={to} title={value}>{text}</Link> : <span className="mono" title={value}>{text}</span>
}

export function Addr({ value, full }) {
  if (!value) return <span className="muted">—</span>
  const label = SYSTEM[value.toLowerCase()]
  return (
    <span className="addr">
      <Hash value={value} to={`/address/${value}`} full={full} />
      {label && <span className="tag">{label}</span>}
    </span>
  )
}

export function Copy({ text }) {
  return (
    <button type="button" className="copy" title="复制" aria-label="复制"
      onClick={() => navigator.clipboard?.writeText(text)}>⧉</button>
  )
}

export function KV({ rows }) {
  return (
    <dl className="kv">
      {rows.filter(Boolean).map(([k, v, hint]) => (
        <div key={k} className="kv-row">
          <dt>{k}{hint && <span className="hint" title={hint}>?</span>}</dt>
          <dd>{v}</dd>
        </div>
      ))}
    </dl>
  )
}

export function Card({ title, extra, children }) {
  return (
    <section className="card">
      {(title || extra) && <div className="card-head"><h2>{title}</h2>{extra}</div>}
      {children}
    </section>
  )
}

export function Empty({ title, children }) {
  return <div className="empty"><h1>{title}</h1>{children}</div>
}

// Status renders loading / syncing / not-found states; returns null when data is ready.
export function Status({ state, what }) {
  if (state.data) return null
  if (state.error instanceof SyncingError) {
    return <Empty title="同步中"><p>浏览器还没有索引到这个{what}，正在自动重试……</p></Empty>
  }
  if (state.error instanceof NotFoundError) return <Empty title={`${what}不存在`}><p>请检查输入是否正确。</p></Empty>
  if (state.error) return <Empty title="加载失败"><p>{state.error.message}</p></Empty>
  return <div className="loading">加载中…</div>
}

export function StatusBadge({ status }) {
  return status === 1
    ? <span className="badge ok">成功</span>
    : <span className="badge bad">失败</span>
}

export function TxTable({ txs, showBlock = true, self }) {
  if (!txs?.length) return <p className="muted pad">暂无交易</p>
  return (
    <div className="table-wrap">
      <table>
        <thead>
          <tr>
            <th>交易哈希</th><th>类型</th>{showBlock && <th>区块</th>}<th>时间</th>
            <th>发送方</th><th></th><th>接收方</th><th className="r">金额 (PQC)</th><th>签名</th>
          </tr>
        </thead>
        <tbody>
          {txs.map((t) => {
            const dir = self ? (t.from === self ? 'out' : 'in') : null
            return (
              <tr key={t.hash}>
                <td><Hash value={t.hash} to={`/tx/${t.hash}`} />{t.status !== 1 && <span className="badge bad sm">失败</span>}</td>
                <td><span className={`kind k-${t.kind}`}>{KIND[t.kind] || t.kind}</span></td>
                {showBlock && <td><Link to={`/block/${t.block}`}>{t.block}</Link></td>}
                <td className="muted nowrap">{ago(t.time)}</td>
                <td><Addr value={t.from} /></td>
                <td>{dir && <span className={`dir ${dir}`}>{dir === 'out' ? '转出' : '转入'}</span>}</td>
                <td>{t.to ? <Addr value={t.to} /> : t.contractAddress ? <span>创建 <Addr value={t.contractAddress} /></span> : '—'}</td>
                <td className="r mono">{formatCoin(t.value)}</td>
                <td><span className="alg">{t.sigAlg.replace('SLH-DSA-SHAKE-', '')}</span></td>
              </tr>
            )
          })}
        </tbody>
      </table>
    </div>
  )
}

export function Pager({ onFirst, onNext, hasNext, atFirst }) {
  return (
    <div className="pager">
      <button type="button" onClick={onFirst} disabled={atFirst}>最新</button>
      <button type="button" onClick={onNext} disabled={!hasNext}>更早 →</button>
    </div>
  )
}

export function TransferTable({ transfers, showToken = true, self }) {
  if (!transfers?.length) return <p className="muted pad">暂无代币转账</p>
  return (
    <div className="table-wrap">
      <table>
        <thead>
          <tr><th>交易哈希</th><th>区块</th><th>时间</th><th>发送方</th><th></th><th>接收方</th><th className="r">数量</th>{showToken && <th>代币</th>}</tr>
        </thead>
        <tbody>
          {transfers.map((t) => {
            const dir = self ? (t.from === self ? 'out' : 'in') : null
            const mint = t.from === ZERO, burn = t.to === ZERO
            return (
              <tr key={`${t.block}-${t.txIndex}-${t.logIndex}`}>
                <td><Hash value={t.txHash} to={`/tx/${t.txHash}`} /></td>
                <td><Link to={`/block/${t.block}`}>{t.block}</Link></td>
                <td className="muted nowrap">{ago(t.time)}</td>
                <td>{mint ? <span className="tag">铸造</span> : <Addr value={t.from} />}</td>
                <td>{dir && <span className={`dir ${dir}`}>{dir === 'out' ? '转出' : '转入'}</span>}</td>
                <td>{burn ? <span className="tag">销毁</span> : <Addr value={t.to} />}</td>
                <td className="r mono">{formatUnits(t.amount, t.decimals)}</td>
                {showToken && <td><Link to={`/token/${t.token}`}>{t.symbol || short(t.token)}</Link></td>}
              </tr>
            )
          })}
        </tbody>
      </table>
    </div>
  )
}

// Signers lists commit-certificate signers ({index, address}) of a block.
export function Signers({ signers, total }) {
  if (!signers) return <span className="muted">—</span>
  return (
    <div>
      <div>{signers.length}{total ? ` / ${total}` : ''} 个验证者签名</div>
      <div className="signers">
        {signers.map((s) => (
          <span key={s.index} className="signer">
            #{s.index}{s.address && <> <Hash value={s.address} to={`/validator/${s.address}`} /></>}
          </span>
        ))}
      </div>
    </div>
  )
}

export function Tabs({ tabs, active, onChange }) {
  return (
    <div className="tabs" role="tablist">
      {tabs.map(([k, label]) => (
        <button key={k} type="button" role="tab" aria-selected={active === k} className={active === k ? 'on' : ''} onClick={() => onChange(k)}>{label}</button>
      ))}
    </div>
  )
}
