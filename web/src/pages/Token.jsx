import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Addr, Card, Copy, Hash, KV, Pager, Status, Tabs, TransferTable } from '../ui.jsx'
import { formatUnits, num } from '../format.js'
import { L } from '../i18n.js'

function Holders({ token, decimals, supply }) {
  const [page, setPage] = useState(1)
  const st = useAPI(`/api/tokens/${token}/holders?limit=25&page=${page}`)
  if (!st.data) return <Status state={st} what={L('持有人', 'holders')} />
  return (
    <>
      <div className="table-wrap">
        <table>
          <thead><tr><th>#</th><th>{L('地址', 'Address')}</th><th className="r">{L('余额', 'Balance')}</th><th className="r">{L('占比', 'Share')}</th></tr></thead>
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
        <button type="button" disabled={page <= 1} onClick={() => setPage(page - 1)}>{L('← 上一页', '← Previous')}</button>
        <button type="button" disabled={!st.data.more} onClick={() => setPage(page + 1)}>{L('下一页 →', 'Next →')}</button>
      </div>
    </>
  )
}

function Transfers({ token }) {
  const [before, setBefore] = useState('')
  const st = useAPI(`/api/tokens/${token}/transfers?limit=25${before ? `&before=${before}` : ''}`)
  if (!st.data) return <Status state={st} what={L('转账', 'transfers')} />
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
  if (!st.data) return <Status state={st} what={L('代币', 'token')} />
  const { token: t, totalSupply } = st.data
  return (
    <>
      <div className="title-row"><h1>{t.name || L('代币', 'Token')} <span className="muted">({t.symbol || '?'})</span></h1></div>
      <Card>
        <KV rows={[
          [L('合约', 'Contract'), <><Hash value={t.address} to={`/address/${t.address}`} full /><Copy text={t.address} /></>],
          [L('总供应量', 'Total supply'), totalSupply != null ? <span className="mono">{formatUnits(totalSupply, t.decimals)} {t.symbol}</span> : '—', L('实时从合约 totalSupply() 读取', 'Read live from the contract\'s totalSupply()')],
          [L('精度', 'Decimals'), t.decimals],
          [L('持有人', 'Holders'), num(t.holderCount)],
          [L('转账次数', 'Transfers'), num(t.transferCount)],
          [L('首次出现', 'First seen'), <Link to={`/block/${t.firstBlock}`}>{L('区块', 'Block')} {num(t.firstBlock)}</Link>],
        ]} />
      </Card>
      <Card>
        <Tabs tabs={[['transfers', L('转账', 'Transfers')], ['holders', L('持有人', 'Holders')]]} active={tab} onChange={setTab} />
        {tab === 'transfers' ? <Transfers token={a} /> : <Holders token={a} decimals={t.decimals} supply={totalSupply} />}
      </Card>
    </>
  )
}
