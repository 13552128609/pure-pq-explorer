import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Addr, Card, Copy, Hash, KV, Pager, Status, Tabs, TransferTable } from '../ui.jsx'
import { formatUnits, num } from '../format.js'

function Holders({ token, decimals, supply }) {
  const [page, setPage] = useState(1)
  const st = useAPI(`/api/tokens/${token}/holders?limit=25&page=${page}`)
  if (!st.data) return <Status state={st} what="持有人" />
  return (
    <>
      <div className="table-wrap">
        <table>
          <thead><tr><th>#</th><th>地址</th><th className="r">余额</th><th className="r">占比</th></tr></thead>
          <tbody>
            {st.data.holders.map((h, i) => (
              <tr key={h.address}>
                <td className="muted">{(page - 1) * 25 + i + 1}</td>
                <td><Addr value={h.address} /></td>
                <td className="r mono">{formatUnits(h.balance, decimals)}</td>
                <td className="r">{supply ? `${(Number((BigInt(h.balance) * 1000000n) / BigInt(supply)) / 10000).toFixed(4)}%` : '—'}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className="pager">
        <button type="button" disabled={page <= 1} onClick={() => setPage(page - 1)}>← 上一页</button>
        <button type="button" disabled={!st.data.more} onClick={() => setPage(page + 1)}>下一页 →</button>
      </div>
    </>
  )
}

function Transfers({ token }) {
  const [before, setBefore] = useState('')
  const st = useAPI(`/api/tokens/${token}/transfers?limit=25${before ? `&before=${before}` : ''}`)
  if (!st.data) return <Status state={st} what="转账" />
  return (
    <>
      <TransferTable transfers={st.data.transfers} showToken={false} />
      <Pager atFirst={!before} hasNext={!!st.data.next} onFirst={() => setBefore('')} onNext={() => setBefore(st.data.next)} />
    </>
  )
}

export default function Token() {
  const { addr } = useParams()
  const a = addr.toLowerCase()
  const [tab, setTab] = useState('transfers')
  const st = useAPI(`/api/tokens/${a}`)
  if (!st.data) return <Status state={st} what="代币" />
  const { token: t, totalSupply } = st.data
  return (
    <>
      <div className="title-row"><h1>{t.name || '代币'} <span className="muted">({t.symbol || '?'})</span></h1></div>
      <Card>
        <KV rows={[
          ['合约', <><Hash value={t.address} to={`/address/${t.address}`} full /><Copy text={t.address} /></>],
          ['总供应量', totalSupply != null ? <span className="mono">{formatUnits(totalSupply, t.decimals)} {t.symbol}</span> : '—', '实时从合约 totalSupply() 读取'],
          ['精度', t.decimals],
          ['持有人', num(t.holderCount)],
          ['转账次数', num(t.transferCount)],
          ['首次出现', <Link to={`/block/${t.firstBlock}`}>区块 {num(t.firstBlock)}</Link>],
        ]} />
      </Card>
      <Card>
        <Tabs tabs={[['transfers', '转账'], ['holders', '持有人']]} active={tab} onChange={setTab} />
        {tab === 'transfers' ? <Transfers token={a} /> : <Holders token={a} decimals={t.decimals} supply={totalSupply} />}
      </Card>
    </>
  )
}
