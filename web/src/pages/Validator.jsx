import { Link, useParams } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Card, Copy, Hash, KV, Status } from '../ui.jsx'
import { formatCoin, num } from '../format.js'
import { Events } from './Validators.jsx'
import { L } from '../i18n.js'

export default function Validator() {
  const { addr } = useParams()
  const a = addr.toLowerCase()
  const st = useAPI(`/api/validators/${a}`, 10000)
  if (!st.data) return <Status state={st} what={L('验证者', 'validator')} />
  const d = st.data
  const s = d.status
  return (
    <>
      <div className="title-row"><h1>{L('验证者', 'Validator')}</h1>{!s && <span className="tag lg">{L('不在当前验证者集合中', 'Not in the current validator set')}</span>}</div>
      <Card>
        <KV rows={[
          [L('地址', 'Address'), <><Hash value={a} to={`/address/${a}`} full /><Copy text={a} /></>],
          s && [L('保证金', 'Bond'), `${formatCoin(s.bond)} PQC`],
          s && [L('本 epoch 参与', 'Participation this epoch'), L(`${s.participationThisEpoch} / ${s.blocksCountedThisEpoch} 块`, `${s.participationThisEpoch} / ${s.blocksCountedThisEpoch} blocks`)],
          s && [L('上个 epoch 奖励', 'Last epoch reward'), `${formatCoin(s.lastEpochReward)} PQC`],
          s && [L('状态', 'Status'), s.jailedThroughEpoch != null ? <span className="badge bad">{L('关押至 epoch', 'Jailed through epoch')} {s.jailedThroughEpoch}</span> : <span className="badge ok">{L('正常', 'Active')}</span>],
          [L('累计奖励（已索引）', 'Total rewards (indexed)'), `${formatCoin(d.rewardTotal)} PQC`],
          [L('提议的区块', 'Blocks proposed'), num(d.blocksProposed)],
        ]} />
      </Card>
      <Card title={L('每个 epoch 的结算', 'Per-epoch settlement')}>
        {!d.rewards.length ? <p className="muted pad">{L('暂无结算记录', 'No settlements yet')}</p> : (
          <div className="table-wrap">
            <table>
              <thead><tr><th>epoch</th><th className="r">{L('参与', 'Signed')}</th><th className="r">{L('参与率', 'Rate')}</th><th className="r">{L('奖励 (PQC)', 'Reward (PQC)')}</th><th className="r">{L('结算后保证金', 'Bond after')}</th><th>{L('标记', 'Flags')}</th></tr></thead>
              <tbody>
                {d.rewards.map((r) => (
                  <tr key={r.epoch}>
                    <td><Link to={`/epoch/${r.epoch}`}>{r.epoch}</Link></td>
                    <td className="r">{r.participation} / {r.blocks}</td>
                    <td className="r">{r.blocks ? `${((r.participation / r.blocks) * 100).toFixed(1)}%` : '—'}</td>
                    <td className="r mono">{formatCoin(r.reward)}</td>
                    <td className="r mono">{formatCoin(r.bond, 2)}</td>
                    <td>{r.jailed && <span className="badge bad sm">{L('关押', 'Jailed')}</span>}{r.inactive && <span className="badge bad sm">{L('不活跃', 'Inactive')}</span>}{r.reward === '0' && !r.jailed && <span className="tag">{L('份额已销毁', 'Share burned')}</span>}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
      <Card title={L('变更与罚没', 'Changes and slashing')}><Events events={d.events} /></Card>
    </>
  )
}
