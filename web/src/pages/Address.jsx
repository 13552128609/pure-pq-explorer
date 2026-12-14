import { lazy, Suspense, useState } from 'react'
import { useParams, useSearchParams } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Card, Copy, Hash, KV, Pager, Status, Tabs, TransferTable, TxTable } from '../ui.jsx'
import { formatCoin, formatUnits, num, systemName } from '../format.js'
import { Link } from 'react-router-dom'
import { L } from '../i18n.js'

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
  if (!info.data) return <Status state={info} what={L('地址', 'address')} />
  const d = info.data
  return (
    <>
      <div className="title-row">
        <h1>{d.isContract ? L('合约', 'Contract') : L('地址', 'Address')}</h1>
        {systemName(a) && <span className="tag lg">{systemName(a)}</span>}
      </div>
      <Card>
        <KV rows={[
          [L('地址', 'Address'), <><Hash value={d.address} full /><Copy text={d.address} /></>],
          [L('余额', 'Balance'), <span className="mono">{formatCoin(d.balance, 18)} PQC</span>],
          ['Nonce', num(d.nonce)],
          [L('交易数', 'Transactions'), num(d.txCount)],
          [L('首次出现', 'First seen'), d.firstBlock != null ? <Link to={`/block/${d.firstBlock}`}>{L('区块', 'Block')} {num(d.firstBlock)}</Link> : <span className="muted">{L('尚无交易', 'No transactions yet')}</span>],
          d.isContract && [L('合约代码', 'Contract code'), L(`${num(d.codeSize)} 字节`, `${num(d.codeSize)} bytes`)],
          d.creatorTx && [L('创建交易', 'Creation tx'), <Hash value={d.creatorTx} to={`/tx/${d.creatorTx}`} />],
          d.blocksProposed && [L('提议的区块', 'Blocks proposed'), <>{num(d.blocksProposed)} <Link to={`/validator/${a}`}>{L('查看验证者 →', 'View validator →')}</Link></>],
          d.verified && [L('源码', 'Source'), <span className="badge ok">{L('已验证', 'Verified')} · {d.verified.name}</span>],
          d.token && ['ERC-20', <Link to={`/token/${a}`}>{d.token.name} ({d.token.symbol}) →</Link>],
        ]} />
      </Card>
      {!!d.holdings?.length && (
        <Card title={L(`代币持仓（${d.holdings.length}）`, `Token holdings (${d.holdings.length})`)}>
          <div className="table-wrap">
            <table>
              <thead><tr><th>{L('代币', 'Token')}</th><th className="r">{L('余额', 'Balance')}</th></tr></thead>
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
        <Tabs tabs={[['txs', L('交易', 'Transactions')], ['tokens', L('代币转账', 'Token transfers')], ...(d.isContract ? [['contract', d.verified ? L('合约 ✓', 'Contract ✓') : L('合约', 'Contract')]] : [])]} active={tab} onChange={(k) => { setTab(k); setSp({}) }} />
        {tab === 'contract' && <Suspense fallback={<div className="loading">{L('加载中…', 'Loading…')}</div>}><Contract address={a} /></Suspense>}
        {tab === 'txs' && (txs.data ? <TxTable txs={txs.data.txs} self={a} /> : <Status state={txs} what={L('交易', 'transaction')} />)}
        {tab === 'txs' && txs.data && <Pager atFirst={!before} hasNext={!!txs.data.next} onFirst={() => setSp({})} onNext={() => setSp({ before: txs.data.next })} />}
        {tab === 'tokens' && (tts.data ? <TransferTable transfers={tts.data.transfers} self={a} /> : <Status state={tts} what={L('转账', 'transfers')} />)}
        {tab === 'tokens' && tts.data && <Pager atFirst={!before} hasNext={!!tts.data.next} onFirst={() => setSp({})} onNext={() => setSp({ before: tts.data.next })} />}
      </Card>
    </>
  )
}
