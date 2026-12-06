import { Link, useParams } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Card, Copy, Hash, KV, Status } from '../ui.jsx'
import { formatCoin, num } from '../format.js'
import { Events } from './Validators.jsx'

export default function Validator() {
  const { addr } = useParams()
  const a = addr.toLowerCase()
  const st = useAPI(`/api/validators/${a}`, 10000)
  if (!st.data) return <Status state={st} what="验证者" />
  const d = st.data
  const s = d.status
  return (
    <>
      <div className="title-row"><h1>验证者</h1>{!s && <span className="tag lg">不在当前验证者集合中</span>}</div>
      <Card>
        <KV rows={[
          ['地址', <><Hash value={a} to={`/address/${a}`} full /><Copy text={a} /></>],
          s && ['保证金', `${formatCoin(s.bond)} PQC`],
          s && ['本 epoch 参与', `${s.participationThisEpoch} / ${s.blocksCountedThisEpoch} 块`],
          s && ['上个 epoch 奖励', `${formatCoin(s.lastEpochReward)} PQC`],
          s && ['状态', s.jailedThroughEpoch != null ? <span className="badge bad">关押至 epoch {s.jailedThroughEpoch}</span> : <span className="badge ok">正常</span>],
          ['累计奖励（已索引）', `${formatCoin(d.rewardTotal)} PQC`],
          ['提议的区块', num(d.blocksProposed)],
        ]} />
      </Card>
      <Card title="每个 epoch 的结算">
        {!d.rewards.length ? <p className="muted pad">暂无结算记录</p> : (
          <div className="table-wrap">
            <table>
              <thead><tr><th>epoch</th><th className="r">参与</th><th className="r">参与率</th><th className="r">奖励 (PQC)</th><th className="r">结算后保证金</th><th>标记</th></tr></thead>
              <tbody>
                {d.rewards.map((r) => (
                  <tr key={r.epoch}>
                    <td><Link to={`/epoch/${r.epoch}`}>{r.epoch}</Link></td>
                    <td className="r">{r.participation} / {r.blocks}</td>
                    <td className="r">{r.blocks ? `${((r.participation / r.blocks) * 100).toFixed(1)}%` : '—'}</td>
                    <td className="r mono">{formatCoin(r.reward)}</td>
                    <td className="r mono">{formatCoin(r.bond, 2)}</td>
                    <td>{r.jailed && <span className="badge bad sm">关押</span>}{r.inactive && <span className="badge bad sm">不活跃</span>}{r.reward === '0' && !r.jailed && <span className="tag">份额已销毁</span>}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
      <Card title="变更与罚没"><Events events={d.events} /></Card>
    </>
  )
}
