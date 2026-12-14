import { Link } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Card, Hash, KV, Status } from '../ui.jsx'
import { ago, formatCoin, num, eventName } from '../format.js'
import { L } from '../i18n.js'

const pct = (a, b) => (b ? `${((a / b) * 100).toFixed(1)}%` : '—')

export default function Validators() {
  const st = useAPI('/api/validators', 5000)
  if (!st.data) return <Status state={st} what={L('验证者', 'validator')} />
  const { set, status, history, events, epochs } = st.data
  const byAddr = Object.fromEntries((status?.validators || []).map((v) => [v.address.toLowerCase(), v]))
  const p = status?.params
  return (
    <>
      <div className="title-row"><h1>{L('验证者', 'Validators')}</h1></div>
      <Card>
        <KV rows={[
          [L('当前 epoch', 'Current epoch'), set ? <><Link to={`/epoch/${set.epoch}`}>{set.epoch}</Link> <span className="muted">· {L(`每 ${num(set.epochLength)} 块一个 epoch`, `${num(set.epochLength)} blocks per epoch`)}</span></> : '—'],
          [L('验证者数量', 'Validators'), set ? L(`${set.validators.length}（法定票数 ${set.quorum}）`, `${set.validators.length} (quorum ${set.quorum})`) : '—', L('BFT：提交需要超过 2/3 的验证者签名', 'BFT: a commit needs signatures from more than 2/3 of validators')],
          status && [L('手续费池', 'Fee pool'), `${formatCoin(BigInt(status.feePool).toString())} PQC`, L('本 epoch 尚未分配的手续费与增发', 'Fees and issuance not yet paid out this epoch')],
          status && [L('累计销毁', 'Total burned'), `${formatCoin(BigInt(status.burnedTotal).toString())} PQC`, L('参与率不足、被关押验证者被没收的份额与舍入零头', 'Shares forfeited for low participation or jailing, plus rounding dust')],
          p && [L('奖励规则', 'Reward rules'), <span className="muted">{L(`提议者拿本块手续费 ${p.proposerShareBps / 100}% + 按父块签名比例最多 ${p.proposerBonusBps / 100}%；epoch 末按参与率分配，参与率低于 ${p.minParticipationBps / 100}% 的份额销毁；双签罚没保证金 ${p.slashBps / 100}% 并关押 ${p.jailEpochs} 个 epoch`, `The proposer gets ${p.proposerShareBps / 100}% of the block's fees plus up to ${p.proposerBonusBps / 100}% by parent-signature ratio; the rest is paid at epoch end by participation, and shares below ${p.minParticipationBps / 100}% participation are burned; double-signing slashes ${p.slashBps / 100}% of the bond and jails for ${p.jailEpochs} epochs`)}</span>],
        ]} />
      </Card>
      <Card title={L('当前验证者集合', 'Current validator set')}>
        <div className="table-wrap">
          <table>
            <thead><tr><th>#</th><th>{L('地址', 'Address')}</th><th>{L('算法', 'Algorithm')}</th><th className="r">{L('保证金 (PQC)', 'Bond (PQC)')}</th><th className="r">{L('本 epoch 参与率', 'Participation')}</th><th className="r">{L('上个 epoch 奖励', 'Last epoch reward')}</th><th className="r">{L('累计奖励（已索引）', 'Total rewards (indexed)')}</th><th className="r">{L('提议区块', 'Proposed')}</th><th>{L('状态', 'Status')}</th></tr></thead>
            <tbody>
              {(set?.validators || []).map((v, i) => {
                const a = v.address.toLowerCase()
                const s = byAddr[a]
                const h = history?.[a]
                return (
                  <tr key={a}>
                    <td className="muted">{i}</td>
                    <td><Hash value={a} to={`/validator/${a}`} /></td>
                    <td><span className="alg">{v.alg.replace('SLH-DSA-SHAKE-', '')}</span></td>
                    <td className="r mono">{s ? formatCoin(s.bond, 2) : '—'}</td>
                    <td className="r">{s ? <>{pct(s.participationThisEpoch, s.blocksCountedThisEpoch)} <span className="muted">({s.participationThisEpoch}/{s.blocksCountedThisEpoch})</span></> : '—'}</td>
                    <td className="r mono">{s ? formatCoin(s.lastEpochReward) : '—'}</td>
                    <td className="r mono">{h ? formatCoin(h.rewardTotal) : '—'}</td>
                    <td className="r">{h ? num(h.blocksProposed) : '—'}</td>
                    <td>{s?.jailedThroughEpoch != null ? <span className="badge bad">{L('关押至 epoch', 'Jailed through epoch')} {s.jailedThroughEpoch}</span> : <span className="badge ok">{L('正常', 'Active')}</span>}</td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
        {!!set?.pendingChanges?.length && (
          <p className="pad muted">{L('下个 epoch 生效的变更：', 'Changes taking effect next epoch: ')}{set.pendingChanges.map((c) => `${eventName(c.op)} ${c.validator.address}`).join(L('；', '; '))}</p>
        )}
      </Card>
      <Card title={L('epoch 结算', 'Epoch settlements')}>
        {!epochs.length ? <p className="muted pad">{L('还没有结算过的 epoch', 'No epoch settled yet')}</p> : (
          <div className="table-wrap">
            <table>
              <thead><tr><th>epoch</th><th>{L('结算区块', 'Settled at')}</th><th>{L('时间', 'Age')}</th><th className="r">{L('计入区块', 'Blocks counted')}</th><th className="r">{L('发放奖励 (PQC)', 'Rewards (PQC)')}</th><th className="r">{L('累计销毁 (PQC)', 'Total burned (PQC)')}</th></tr></thead>
              <tbody>
                {epochs.map((e) => (
                  <tr key={e.epoch}>
                    <td><Link to={`/epoch/${e.epoch}`}>{e.epoch}</Link></td>
                    <td><Link to={`/block/${e.endBlock}`}>{num(e.endBlock)}</Link></td>
                    <td className="muted nowrap">{ago(e.time)}</td>
                    <td className="r">{e.blocks}</td>
                    <td className="r mono">{formatCoin(e.rewardTotal)}</td>
                    <td className="r mono">{formatCoin(e.burnedTotal)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
      <Card title={L('验证者变更与罚没', 'Validator changes and slashing')}>
        <Events events={events} />
      </Card>
    </>
  )
}

export function Events({ events }) {
  if (!events?.length) return <p className="muted pad">{L('暂无记录', 'No records')}</p>
  return (
    <div className="table-wrap">
      <table>
        <thead><tr><th>{L('事件', 'Event')}</th><th>{L('验证者', 'Validator')}</th><th>epoch</th><th>{L('说明', 'Detail')}</th><th>{L('交易', 'Tx')}</th><th>{L('时间', 'Age')}</th></tr></thead>
        <tbody>
          {events.map((e) => (
            <tr key={`${e.block}-${e.txIndex}`}>
              <td><span className={`badge ${e.kind === 'slash' ? 'bad' : e.kind === 'add' ? 'ok' : ''}`}>{eventName(e.kind)}</span></td>
              <td><Hash value={e.validator} to={`/validator/${e.validator}`} /></td>
              <td><Link to={`/epoch/${e.epoch}`}>{e.epoch}</Link></td>
              <td className="muted">{e.detail}</td>
              <td><Hash value={e.txHash} to={`/tx/${e.txHash}`} /></td>
              <td className="muted nowrap">{ago(e.time)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
