import { Link } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Card, Hash, KV, Status } from '../ui.jsx'
import { ago, formatCoin, num, EVENT } from '../format.js'

const pct = (a, b) => (b ? `${((a / b) * 100).toFixed(1)}%` : '—')

export default function Validators() {
  const st = useAPI('/api/validators', 5000)
  if (!st.data) return <Status state={st} what="验证者" />
  const { set, status, history, events, epochs } = st.data
  const byAddr = Object.fromEntries((status?.validators || []).map((v) => [v.address.toLowerCase(), v]))
  const p = status?.params
  return (
    <>
      <div className="title-row"><h1>验证者</h1></div>
      <Card>
        <KV rows={[
          ['当前 epoch', set ? <><Link to={`/epoch/${set.epoch}`}>{set.epoch}</Link> <span className="muted">· 每 {num(set.epochLength)} 块一个 epoch</span></> : '—'],
          ['验证者数量', set ? `${set.validators.length}（法定票数 ${set.quorum}）` : '—', 'BFT：提交需要超过 2/3 的验证者签名'],
          status && ['手续费池', `${formatCoin(BigInt(status.feePool).toString())} PQC`, '本 epoch 尚未分配的手续费与增发'],
          status && ['累计销毁', `${formatCoin(BigInt(status.burnedTotal).toString())} PQC`, '参与率不足、被关押验证者被没收的份额与舍入零头'],
          p && ['奖励规则', <span className="muted">提议者拿本块手续费 {p.proposerShareBps / 100}% + 按父块签名比例最多 {p.proposerBonusBps / 100}%；epoch 末按参与率分配，参与率低于 {p.minParticipationBps / 100}% 的份额销毁；双签罚没保证金 {p.slashBps / 100}% 并关押 {p.jailEpochs} 个 epoch</span>],
        ]} />
      </Card>
      <Card title="当前验证者集合">
        <div className="table-wrap">
          <table>
            <thead><tr><th>#</th><th>地址</th><th>算法</th><th className="r">保证金 (PQC)</th><th className="r">本 epoch 参与率</th><th className="r">上个 epoch 奖励</th><th className="r">累计奖励（已索引）</th><th className="r">提议区块</th><th>状态</th></tr></thead>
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
                    <td>{s?.jailedThroughEpoch != null ? <span className="badge bad">关押至 epoch {s.jailedThroughEpoch}</span> : <span className="badge ok">正常</span>}</td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
        {!!set?.pendingChanges?.length && (
          <p className="pad muted">下个 epoch 生效的变更：{set.pendingChanges.map((c) => `${c.op === 'add' ? '加入' : '移除'} ${c.validator.address}`).join('；')}</p>
        )}
      </Card>
      <Card title="epoch 结算">
        {!epochs.length ? <p className="muted pad">还没有结算过的 epoch</p> : (
          <div className="table-wrap">
            <table>
              <thead><tr><th>epoch</th><th>结算区块</th><th>时间</th><th className="r">计入区块</th><th className="r">发放奖励 (PQC)</th><th className="r">累计销毁 (PQC)</th></tr></thead>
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
      <Card title="验证者变更与罚没">
        <Events events={events} />
      </Card>
    </>
  )
}

export function Events({ events }) {
  if (!events?.length) return <p className="muted pad">暂无记录</p>
  return (
    <div className="table-wrap">
      <table>
        <thead><tr><th>事件</th><th>验证者</th><th>epoch</th><th>说明</th><th>交易</th><th>时间</th></tr></thead>
        <tbody>
          {events.map((e) => (
            <tr key={`${e.block}-${e.txIndex}`}>
              <td><span className={`badge ${e.kind === 'slash' ? 'bad' : e.kind === 'add' ? 'ok' : ''}`}>{EVENT[e.kind] || e.kind}</span></td>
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
