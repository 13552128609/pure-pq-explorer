import { Link } from 'react-router-dom'
import { NotFoundError, SyncingError } from './api.js'
import { systemName, short, kindName, formatCoin, formatUnits, ago } from './format.js'
import { L } from './i18n.js'

const ZERO = '0x0000000000000000000000000000000000000000'

export function Hash({ value, to, full }) {
  if (!value) return <span className="muted">—</span>
  const text = full ? value : short(value)
  return to ? <Link className="mono" to={to} title={value}>{text}</Link> : <span className="mono" title={value}>{text}</span>
}

export function Addr({ value, full }) {
  if (!value) return <span className="muted">—</span>
  const label = systemName(value)
  return (
    <span className="addr">
      <Hash value={value} to={`/address/${value}`} full={full} />
      {label && <span className="tag">{label}</span>}
    </span>
  )
}

export function Copy({ text }) {
  return (
    <button type="button" className="copy" title={L('复制', 'Copy')} aria-label={L('复制', 'Copy')}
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
    return <Empty title={L('同步中', 'Syncing')}><p>{L(`浏览器还没有索引到这个${what}，正在自动重试……`, `The explorer has not indexed this ${what} yet. Retrying automatically…`)}</p></Empty>
  }
  if (state.error instanceof NotFoundError) return <Empty title={L(`${what}不存在`, `${what[0].toUpperCase() + what.slice(1)} not found`)}><p>{L('请检查输入是否正确。', 'Please check what you entered.')}</p></Empty>
  if (state.error) return <Empty title={L('加载失败', 'Failed to load')}><p>{state.error.message}</p></Empty>
  return <div className="loading">{L('加载中…', 'Loading…')}</div>
}

export function StatusBadge({ status }) {
  return status === 1
    ? <span className="badge ok">{L('成功', 'Success')}</span>
    : <span className="badge bad">{L('失败', 'Failed')}</span>
}

export function TxTable({ txs, showBlock = true, self }) {
  if (!txs?.length) return <p className="muted pad">{L('暂无交易', 'No transactions')}</p>
  return (
    <div className="table-wrap">
      <table>
        <thead>
          <tr>
            <th>{L('交易哈希', 'Tx hash')}</th><th>{L('类型', 'Type')}</th>{showBlock && <th>{L('区块', 'Block')}</th>}<th>{L('时间', 'Age')}</th>
            <th>{L('发送方', 'From')}</th><th></th><th>{L('接收方', 'To')}</th><th className="r">{L('金额 (PQC)', 'Value (PQC)')}</th><th>{L('签名', 'Signature')}</th>
          </tr>
        </thead>
        <tbody>
          {txs.map((t) => {
            const dir = self ? (t.from === self ? 'out' : 'in') : null
            return (
              <tr key={t.hash}>
                <td><Hash value={t.hash} to={`/tx/${t.hash}`} />{t.status !== 1 && <span className="badge bad sm">{L('失败', 'Failed')}</span>}</td>
                <td><span className={`kind k-${t.kind}`}>{kindName(t.kind)}</span></td>
                {showBlock && <td><Link to={`/block/${t.block}`}>{t.block}</Link></td>}
                <td className="muted nowrap">{ago(t.time)}</td>
                <td><Addr value={t.from} /></td>
                <td>{dir && <span className={`dir ${dir}`}>{dir === 'out' ? L('转出', 'OUT') : L('转入', 'IN')}</span>}</td>
                <td>{t.to ? <Addr value={t.to} /> : t.contractAddress ? <span>{L('创建', 'Create')} <Addr value={t.contractAddress} /></span> : '—'}</td>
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
      <button type="button" onClick={onFirst} disabled={atFirst}>{L('最新', 'Latest')}</button>
      <button type="button" onClick={onNext} disabled={!hasNext}>{L('更早 →', 'Older →')}</button>
    </div>
  )
}

export function TransferTable({ transfers, showToken = true, self }) {
  if (!transfers?.length) return <p className="muted pad">{L('暂无代币转账', 'No token transfers')}</p>
  return (
    <div className="table-wrap">
      <table>
        <thead>
          <tr><th>{L('交易哈希', 'Tx hash')}</th><th>{L('区块', 'Block')}</th><th>{L('时间', 'Age')}</th><th>{L('发送方', 'From')}</th><th></th><th>{L('接收方', 'To')}</th><th className="r">{L('数量', 'Amount')}</th>{showToken && <th>{L('代币', 'Token')}</th>}</tr>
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
                <td>{mint ? <span className="tag">{L('铸造', 'Mint')}</span> : <Addr value={t.from} />}</td>
                <td>{dir && <span className={`dir ${dir}`}>{dir === 'out' ? L('转出', 'OUT') : L('转入', 'IN')}</span>}</td>
                <td>{burn ? <span className="tag">{L('销毁', 'Burn')}</span> : <Addr value={t.to} />}</td>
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
      <div>{signers.length}{total ? ` / ${total}` : ''} {L('个验证者签名', 'validator signatures')}</div>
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
