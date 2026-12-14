import { Link, useSearchParams } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Card, Hash, Status, TransferTable } from '../ui.jsx'
import { num } from '../format.js'
import { L } from '../i18n.js'

export default function Tokens() {
  const [sp, setSp] = useSearchParams()
  const page = Number(sp.get('page') || 1)
  const st = useAPI(`/api/tokens?limit=25&page=${page}`)
  const tt = useAPI('/api/token-transfers?limit=15', 5000)
  if (!st.data) return <Status state={st} what={L('代币', 'token')} />
  return (
    <>
      <Card title={L(`ERC-20 代币（${num(st.data.total)}）`, `ERC-20 tokens (${num(st.data.total)})`)}>
        {!st.data.tokens.length ? <p className="muted pad">{L('还没有代币', 'No tokens yet')}</p> : (
          <div className="table-wrap">
            <table>
              <thead><tr><th>{L('代币', 'Token')}</th><th>{L('合约', 'Contract')}</th><th className="r">{L('持有人', 'Holders')}</th><th className="r">{L('转账次数', 'Transfers')}</th><th className="r">{L('精度', 'Decimals')}</th><th>{L('首次出现', 'First seen')}</th></tr></thead>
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
          <button type="button" disabled={page <= 1} onClick={() => setSp(page > 2 ? { page: page - 1 } : {})}>{L('← 上一页', '← Previous')}</button>
          <button type="button" disabled={st.data.tokens.length < 25} onClick={() => setSp({ page: page + 1 })}>{L('下一页 →', 'Next →')}</button>
        </div>
      </Card>
      <Card title={L('最新代币转账', 'Latest token transfers')}>{tt.data ? <TransferTable transfers={tt.data.transfers} /> : <Status state={tt} what={L('转账', 'transfers')} />}</Card>
    </>
  )
}
