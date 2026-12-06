import { Link } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Addr, Card, Hash, Status } from '../ui.jsx'
import { ago, num } from '../format.js'

function Stat({ label, value, sub }) {
  return <div className="stat"><div className="stat-label">{label}</div><div className="stat-value">{value}</div>{sub && <div className="stat-sub">{sub}</div>}</div>
}

const STEP = { newHeight: '新高度', propose: '提议', prevote: '预投票', precommit: '预提交', commit: '提交' }

export default function Home() {
  const stats = useAPI('/api/stats', 3000)
  const blocks = useAPI('/api/blocks?limit=10', 3000)
  const txs = useAPI('/api/txs?limit=10', 3000)
  const s = stats.data
  if (!s) return <Status state={stats} what="数据" />
  const v = s.validators
  const c = s.consensus
  const lag = s.nodeHeight - s.indexedHeight
  return (
    <>
      <div className="stats">
        <Stat label="区块高度" value={num(s.indexedHeight)} sub={lag > 1 ? `节点 ${num(s.nodeHeight)}，索引中` : '已同步'} />
        <Stat label="平均出块间隔" value={s.avgBlockTime ? `${s.avgBlockTime.toFixed(2)} 秒` : '—'} sub="最近 100 块" />
        <Stat label="TPS" value={s.tps != null ? s.tps.toFixed(2) : '—'} sub="最近 100 块" />
        <Stat label="交易总数" value={num(s.txsTotal)} sub={`${num(s.addressesTotal)} 个地址`} />
        <Stat label="验证者" value={v ? `${v.validators?.length ?? 0}` : '—'} sub={v ? `法定票数 ${v.quorum} · epoch ${v.epoch}` : ''} />
        <Stat label="共识" value={c ? `高度 ${num(c.height)}` : '非验证者节点'} sub={c ? `第 ${c.round} 轮 · ${STEP[c.step] ?? c.step}` : '已提交的区块即最终确定'} />
      </div>
      <div className="grid2">
        <Card title="最新区块" extra={<Link to="/blocks">全部 →</Link>}>
          <ul className="feed">
            {(blocks.data?.blocks || []).map((b) => (
              <li key={b.number}>
                <div className="feed-main"><Link className="big" to={`/block/${b.number}`}>#{num(b.number)}</Link><span className="muted">{ago(b.time)}</span></div>
                <div className="feed-sub">提议者 <Addr value={b.proposer} /> · {b.txCount} 笔交易</div>
              </li>
            ))}
          </ul>
        </Card>
        <Card title="最新交易" extra={<Link to="/txs">全部 →</Link>}>
          <ul className="feed">
            {(txs.data?.txs || []).map((t) => (
              <li key={t.hash}>
                <div className="feed-main"><Hash value={t.hash} to={`/tx/${t.hash}`} /><span className="muted">{ago(t.time)}</span></div>
                <div className="feed-sub"><Addr value={t.from} /> → {t.to ? <Addr value={t.to} /> : '合约创建'}</div>
              </li>
            ))}
            {txs.data && !txs.data.txs.length && <li className="muted">暂无交易</li>}
          </ul>
        </Card>
      </div>
    </>
  )
}

