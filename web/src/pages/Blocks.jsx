import { Link, useSearchParams } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Addr, Card, Pager, Status } from '../ui.jsx'
import { ago, bytes, num } from '../format.js'
import { L } from '../i18n.js'

export default function Blocks() {
  const [sp, setSp] = useSearchParams()
  const before = sp.get('before')
  const st = useAPI(`/api/blocks?limit=25${before ? `&before=${before}` : ''}`, before ? 0 : 5000)
  if (!st.data) return <Status state={st} what={L('区块', 'block')} />
  return (
    <Card title={L('区块', 'Blocks')}>
      <div className="table-wrap">
        <table>
          <thead><tr><th>{L('区块', 'Block')}</th><th>{L('时间', 'Age')}</th><th>{L('提议者', 'Proposer')}</th><th className="r">{L('交易', 'Txs')}</th><th className="r">{L('Gas 使用', 'Gas used')}</th><th className="r">{L('大小', 'Size')}</th></tr></thead>
          <tbody>
            {st.data.blocks.map((b) => (
              <tr key={b.number}>
                <td><Link to={`/block/${b.number}`}>{num(b.number)}</Link></td>
                <td className="muted nowrap">{ago(b.time)}</td>
                <td><Addr value={b.proposer} /></td>
                <td className="r">{b.txCount}</td>
                <td className="r">{num(b.gasUsed)} <span className="muted">({((b.gasUsed / b.gasLimit) * 100).toFixed(1)}%)</span></td>
                <td className="r">{bytes(b.size)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <Pager atFirst={!before} hasNext={!!st.data.next} onFirst={() => setSp({})} onNext={() => setSp({ before: st.data.next })} />
    </Card>
  )
}
