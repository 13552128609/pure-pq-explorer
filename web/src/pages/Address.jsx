import { lazy, Suspense, useState } from 'react'
import { useParams, useSearchParams } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Card, Copy, Hash, KV, Pager, Status, Tabs, TransferTable, TxTable } from '../ui.jsx'
import { formatCoin, formatUnits, num, SYSTEM } from '../format.js'
import { Link } from 'react-router-dom'

const Contract = lazy(() => import('./Contract.jsx'))

export default function Address() {
  const { addr } = useParams()
  const a = addr.toLowerCase()
  const [sp, setSp] = useSearchParams()
  const before = sp.get('before')
  const [tab, setTab] = useState('txs')
  const info = useAPI(`/api/addresses/${a}`)
  const txs = useAPI(tab === 'txs' ? `/api/addresses/${a}/txs?limit=25${before ? `&before=${before}` : ''}` : null)
  const tts = useAPI(tab === 'tokens' ? `/api/addresses/${a}/transfers?limit=25${before ? `&before=${before}` : ''}` : null)
  if (!info.data) return <Status state={info} what="地址" />
  const d = info.data
  return (
    <>
      <div className="title-row">
        <h1>{d.isContract ? '合约' : '地址'}</h1>
        {SYSTEM[a] && <span className="tag lg">{SYSTEM[a]}</span>}
      </div>
      <Card>
        <KV rows={[
          ['地址', <><Hash value={d.address} full /><Copy text={d.address} /></>],
          ['余额', <span className="mono">{formatCoin(d.balance, 18)} PQC</span>],
          ['Nonce', num(d.nonce)],
          ['交易数', num(d.txCount)],
          ['首次出现', d.firstBlock != null ? <Link to={`/block/${d.firstBlock}`}>区块 {num(d.firstBlock)}</Link> : <span className="muted">尚无交易</span>],
          d.isContract && ['合约代码', `${num(d.codeSize)} 字节`],
          d.creatorTx && ['创建交易', <Hash value={d.creatorTx} to={`/tx/${d.creatorTx}`} />],
          d.blocksProposed && ['提议的区块', <>{num(d.blocksProposed)} <Link to={`/validator/${a}`}>查看验证者 →</Link></>],
          d.verified && ['源码', <span className="badge ok">已验证 · {d.verified.name}</span>],
          d.token && ['ERC-20', <Link to={`/token/${a}`}>{d.token.name} ({d.token.symbol}) →</Link>],
        ]} />
      </Card>
      {!!d.holdings?.length && (
        <Card title={`代币持仓（${d.holdings.length}）`}>
          <div className="table-wrap">
            <table>
              <thead><tr><th>代币</th><th className="r">余额</th></tr></thead>
              <tbody>
                {d.holdings.map((h) => (
                  <tr key={h.token}>
                    <td><Link to={`/token/${h.token}`}><b>{h.symbol || '?'}</b></Link> <span className="muted">{h.name}</span></td>
                    <td className="r mono">{formatUnits(h.balance, h.decimals)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      )}
      <Card>
        <Tabs tabs={[['txs', '交易'], ['tokens', '代币转账'], ...(d.isContract ? [['contract', d.verified ? '合约 ✓' : '合约']] : [])]} active={tab} onChange={(k) => { setTab(k); setSp({}) }} />
        {tab === 'contract' && <Suspense fallback={<div className="loading">加载中…</div>}><Contract address={a} /></Suspense>}
        {tab === 'txs' && (txs.data ? <TxTable txs={txs.data.txs} self={a} /> : <Status state={txs} what="交易" />)}
        {tab === 'txs' && txs.data && <Pager atFirst={!before} hasNext={!!txs.data.next} onFirst={() => setSp({})} onNext={() => setSp({ before: txs.data.next })} />}
        {tab === 'tokens' && (tts.data ? <TransferTable transfers={tts.data.transfers} self={a} /> : <Status state={tts} what="转账" />)}
        {tab === 'tokens' && tts.data && <Pager atFirst={!before} hasNext={!!tts.data.next} onFirst={() => setSp({})} onNext={() => setSp({ before: tts.data.next })} />}
      </Card>
    </>
  )
}
