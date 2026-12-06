import { Link, useSearchParams } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Addr, Card, Pager, Status } from '../ui.jsx'
import { ago, bytes, num } from '../format.js'

export default function Blocks() {
  const [sp, setSp] = useSearchParams()
  const before = sp.get('before')
  const st = useAPI(`/api/blocks?limit=25${before ? `&before=${before}` : ''}`, before ? 0 : 5000)
  if (!st.data) return <Status state={st} what="区块" />
  return (
    <Card title="区块">
      <div className="table-wrap">
        <table>
          <thead><tr><th>区块</th><th>时间</th><th>提议者</th><th className="r">交易</th><th className="r">Gas 使用</th><th className="r">大小</th></tr></thead>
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
