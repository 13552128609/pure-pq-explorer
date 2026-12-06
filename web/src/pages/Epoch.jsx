import { Link, useParams } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Card, Hash, KV, Status } from '../ui.jsx'
import { dateTime, formatCoin, num } from '../format.js'

export default function Epoch() {
  const { n } = useParams()
  const st = useAPI(`/api/epochs/${n}`)
  if (!st.data) return <Status state={st} what="epoch" />
  const { settlement: s, rewards, valset } = st.data
  const e = Number(n)
  return (
    <>
      <div className="title-row">
        <h1>epoch {num(e)}</h1>
        <div className="nav-btns">
          {e > 0 && <Link className="btn" to={`/epoch/${e - 1}`}>← 上一个</Link>}
          <Link className="btn" to={`/epoch/${e + 1}`}>下一个 →</Link>
        </div>
      </div>
      <Card>
        <KV rows={[
          ['状态', s ? <span className="badge ok">已结算</span> : <span className="badge">进行中</span>],
          s && ['结算区块', <><Link to={`/block/${s.endBlock}`}>{num(s.endBlock)}</Link> <span className="muted">{dateTime(s.time)}</span></>],
          s && ['计入区块数', s.blocks, '本 epoch 中记录了父块签名者的区块数，即参与率的分母'],
          s && ['发放奖励', `${formatCoin(s.rewardTotal)} PQC`],
          s && ['结算后累计销毁', `${formatCoin(s.burnedTotal)} PQC`],
          valset && ['验证者', `${valset.validators.length} 个，法定票数 ${valset.quorum}`],
        ]} />
      </Card>
      <Card title="验证者集合与结算">
        <div className="table-wrap">
          <table>
            <thead><tr><th>#</th><th>验证者</th><th className="r">参与</th><th className="r">奖励 (PQC)</th><th className="r">保证金</th><th>标记</th></tr></thead>
            <tbody>
              {(valset?.validators || rewards || []).map((v, i) => {
                const a = v.address || v.validator
                const r = rewards?.find((x) => x.validator === a)
                return (
                  <tr key={a}>
                    <td className="muted">{i}</td>
                    <td><Hash value={a} to={`/validator/${a}`} /></td>
                    <td className="r">{r ? `${r.participation} / ${r.blocks}` : '—'}</td>
                    <td className="r mono">{r ? formatCoin(r.reward) : '—'}</td>
                    <td className="r mono">{r ? formatCoin(r.bond, 2) : '—'}</td>
                    <td>{r?.jailed && <span className="badge bad sm">关押</span>}{r?.inactive && <span className="badge bad sm">不活跃</span>}</td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      </Card>
    </>
  )
}
