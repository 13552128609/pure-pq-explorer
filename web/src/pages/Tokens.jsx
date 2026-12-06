import { Link, useSearchParams } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Card, Hash, Status, TransferTable } from '../ui.jsx'
import { num } from '../format.js'

export default function Tokens() {
  const [sp, setSp] = useSearchParams()
  const page = Number(sp.get('page') || 1)
  const st = useAPI(`/api/tokens?limit=25&page=${page}`)
  const tt = useAPI('/api/token-transfers?limit=15', 5000)
  if (!st.data) return <Status state={st} what="代币" />
  return (
    <>
      <Card title={`ERC-20 代币（${num(st.data.total)}）`}>
        {!st.data.tokens.length ? <p className="muted pad">还没有代币</p> : (
          <div className="table-wrap">
            <table>
              <thead><tr><th>代币</th><th>合约</th><th className="r">持有人</th><th className="r">转账次数</th><th className="r">精度</th><th>首次出现</th></tr></thead>
              <tbody>
                {st.data.tokens.map((t) => (
                  <tr key={t.address}>
                    <td><Link to={`/token/${t.address}`}><b>{t.symbol || '?'}</b></Link> <span className="muted">{t.name}</span></td>
                    <td><Hash value={t.address} to={`/token/${t.address}`} /></td>
                    <td className="r">{num(t.holderCount)}</td>
                    <td className="r">{num(t.transferCount)}</td>
                    <td className="r">{t.decimals}</td>
                    <td><Link to={`/block/${t.firstBlock}`}>{num(t.firstBlock)}</Link></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        <div className="pager">
          <button type="button" disabled={page <= 1} onClick={() => setSp(page > 2 ? { page: page - 1 } : {})}>← 上一页</button>
          <button type="button" disabled={st.data.tokens.length < 25} onClick={() => setSp({ page: page + 1 })}>下一页 →</button>
        </div>
      </Card>
      <Card title="最新代币转账">{tt.data ? <TransferTable transfers={tt.data.transfers} /> : <Status state={tt} what="转账" />}</Card>
    </>
  )
}
