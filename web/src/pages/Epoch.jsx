import { Link, useParams } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Card, Hash, KV, Status } from '../ui.jsx'
import { dateTime, formatCoin, num } from '../format.js'
import { L } from '../i18n.js'

export default function Epoch() {
  const { n } = useParams()
  const st = useAPI(`/api/epochs/${n}`)
  if (!st.data) return <Status state={st} what={L('epoch', 'epoch')} />
  const { settlement: s, rewards, valset } = st.data
  const e = Number(n)
  return (
    <>
      <div className="title-row">
        <h1>epoch {num(e)}</h1>
        <div className="nav-btns">
          {e > 0 && <Link className="btn" to={`/epoch/${e - 1}`}>{L('← 上一个', '← Previous')}</Link>}
          <Link className="btn" to={`/epoch/${e + 1}`}>{L('下一个 →', 'Next →')}</Link>
        </div>
      </div>
      <Card>
        <KV rows={[
          [L('状态', 'Status'), s ? <span className="badge ok">{L('已结算', 'Settled')}</span> : <span className="badge">{L('进行中', 'In progress')}</span>],
          s && [L('结算区块', 'Settled at block'), <><Link to={`/block/${s.endBlock}`}>{num(s.endBlock)}</Link> <span className="muted">{dateTime(s.time)}</span></>],
          s && [L('计入区块数', 'Blocks counted'), s.blocks, L('本 epoch 中记录了父块签名者的区块数，即参与率的分母', 'Blocks in this epoch that recorded parent signers: the denominator of participation')],
          s && [L('发放奖励', 'Rewards paid'), `${formatCoin(s.rewardTotal)} PQC`],
          s && [L('结算后累计销毁', 'Total burned after settlement'), `${formatCoin(s.burnedTotal)} PQC`],
          valset && [L('验证者', 'Validators'), L(`${valset.validators.length} 个，法定票数 ${valset.quorum}`, `${valset.validators.length}, quorum ${valset.quorum}`)],
        ]} />
      </Card>
      <Card title={L('验证者集合与结算', 'Validator set and settlement')}>
        <div className="table-wrap">
          <table>
            <thead><tr><th>#</th><th>{L('验证者', 'Validator')}</th><th className="r">{L('参与', 'Signed')}</th><th className="r">{L('奖励 (PQC)', 'Reward (PQC)')}</th><th className="r">{L('保证金', 'Bond')}</th><th>{L('标记', 'Flags')}</th></tr></thead>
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
                    <td>{r?.jailed && <span className="badge bad sm">{L('关押', 'Jailed')}</span>}{r?.inactive && <span className="badge bad sm">{L('不活跃', 'Inactive')}</span>}</td>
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
