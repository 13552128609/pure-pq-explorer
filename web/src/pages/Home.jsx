import { Link } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Addr, Card, Hash, Status } from '../ui.jsx'
import { ago, num } from '../format.js'
import { L } from '../i18n.js'

function Stat({ label, value, sub }) {
  return <div className="stat"><div className="stat-label">{label}</div><div className="stat-value">{value}</div>{sub && <div className="stat-sub">{sub}</div>}</div>
}

const STEP = { newHeight: ['新高度', 'new height'], propose: ['提议', 'propose'], prevote: ['预投票', 'prevote'], precommit: ['预提交', 'precommit'], commit: ['提交', 'commit'] }

export default function Home() {
  const stats = useAPI('/api/stats', 3000)
  const blocks = useAPI('/api/blocks?limit=10', 3000)
  const txs = useAPI('/api/txs?limit=10', 3000)
  const s = stats.data
  if (!s) return <Status state={stats} what={L('数据', 'data')} />
  const v = s.validators
  const c = s.consensus
  const lag = s.nodeHeight - s.indexedHeight
  return (
    <>
      <div className="stats">
        <Stat label={L('区块高度', 'Block height')} value={num(s.indexedHeight)} sub={lag > 1 ? L(`节点 ${num(s.nodeHeight)}，索引中`, `node at ${num(s.nodeHeight)}, indexing`) : L('已同步', 'in sync')} />
        <Stat label={L('平均出块间隔', 'Avg block time')} value={s.avgBlockTime ? L(`${s.avgBlockTime.toFixed(2)} 秒`, `${s.avgBlockTime.toFixed(2)} s`) : '—'} sub={L('最近 100 块', 'last 100 blocks')} />
        <Stat label="TPS" value={s.tps != null ? s.tps.toFixed(2) : '—'} sub={L('最近 100 块', 'last 100 blocks')} />
        <Stat label={L('交易总数', 'Transactions')} value={num(s.txsTotal)} sub={L(`${num(s.addressesTotal)} 个地址`, `${num(s.addressesTotal)} addresses`)} />
        <Stat label={L('验证者', 'Validators')} value={v ? `${v.validators?.length ?? 0}` : '—'} sub={v ? L(`法定票数 ${v.quorum} · epoch ${v.epoch}`, `quorum ${v.quorum} · epoch ${v.epoch}`) : ''} />
        <Stat label={L('共识', 'Consensus')} value={c ? L(`高度 ${num(c.height)}`, `height ${num(c.height)}`) : L('非验证者节点', 'Non-validator node')} sub={c ? L(`第 ${c.round} 轮 · ${STEP[c.step]?.[0] ?? c.step}`, `round ${c.round} · ${STEP[c.step]?.[1] ?? c.step}`) : L('已提交的区块即最终确定', 'committed blocks are final')} />
      </div>
      <div className="grid2">
        <Card title={L('最新区块', 'Latest blocks')} extra={<Link to="/blocks">{L('全部 →', 'View all →')}</Link>}>
          <ul className="feed">
            {(blocks.data?.blocks || []).map((b) => (
              <li key={b.number}>
                <div className="feed-main"><Link className="big" to={`/block/${b.number}`}>#{num(b.number)}</Link><span className="muted">{ago(b.time)}</span></div>
                <div className="feed-sub">{L('提议者', 'Proposer')} <Addr value={b.proposer} /> · {L(`${b.txCount} 笔交易`, `${b.txCount} txs`)}</div>
              </li>
            ))}
          </ul>
        </Card>
        <Card title={L('最新交易', 'Latest transactions')} extra={<Link to="/txs">{L('全部 →', 'View all →')}</Link>}>
          <ul className="feed">
            {(txs.data?.txs || []).map((t) => (
              <li key={t.hash}>
                <div className="feed-main"><Hash value={t.hash} to={`/tx/${t.hash}`} /><span className="muted">{ago(t.time)}</span></div>
                <div className="feed-sub"><Addr value={t.from} /> → {t.to ? <Addr value={t.to} /> : L('合约创建', 'Contract creation')}</div>
              </li>
            ))}
            {txs.data && !txs.data.txs.length && <li className="muted">{L('暂无交易', 'No transactions')}</li>}
          </ul>
        </Card>
      </div>
    </>
  )
}

