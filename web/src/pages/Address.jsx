import { useParams, useSearchParams } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Card, Copy, Hash, KV, Pager, Status, TxTable } from '../ui.jsx'
import { formatCoin, num, SYSTEM } from '../format.js'
import { Link } from 'react-router-dom'

export default function Address() {
  const { addr } = useParams()
  const a = addr.toLowerCase()
  const [sp, setSp] = useSearchParams()
  const before = sp.get('before')
  const info = useAPI(`/api/addresses/${a}`)
  const txs = useAPI(`/api/addresses/${a}/txs?limit=25${before ? `&before=${before}` : ''}`)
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
          d.blocksProposed && ['提议的区块', num(d.blocksProposed)],
        ]} />
      </Card>
      <Card title="交易">
        {txs.data ? <TxTable txs={txs.data.txs} self={a} /> : <Status state={txs} what="交易" />}
        {txs.data && <Pager atFirst={!before} hasNext={!!txs.data.next} onFirst={() => setSp({})} onNext={() => setSp({ before: txs.data.next })} />}
      </Card>
    </>
  )
}
