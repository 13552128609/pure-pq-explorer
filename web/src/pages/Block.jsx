import { Link, useParams } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Addr, Card, Copy, Hash, KV, Status, TxTable } from '../ui.jsx'
import { bytes, dateTime, ago, num } from '../format.js'

function Signers({ indexes, validators }) {
  if (!indexes) return <span className="muted">—</span>
  const n = validators?.length
  return (
    <div>
      <div>{indexes.length}{n ? ` / ${n}` : ''} 个验证者签名</div>
      <div className="signers">
        {indexes.map((i) => (
          <span key={i} className="signer" title={validators?.[i]?.address || ''}>
            #{i}{validators?.[i] && <> <Hash value={validators[i].address} to={`/address/${validators[i].address}`} /></>}
          </span>
        ))}
      </div>
    </div>
  )
}

export default function Block() {
  const { id } = useParams()
  const st = useAPI(`/api/blocks/${id}`)
  const stats = useAPI('/api/stats')
  if (!st.data) return <Status state={st} what="区块" />
  const { block: b, txs, commit, parentSignerIndexes } = st.data
  const vals = stats.data?.validators?.validators
  let commitView
  if (commit.source === 'genesis') commitView = <span className="muted">创世块没有提交证书</span>
  else if (commit.source === 'pending') commitView = <span className="muted">等待下一个区块记录签名者…</span>
  else commitView = <Signers indexes={commit.signerIndexes || []} validators={vals} />
  return (
    <>
      <div className="title-row">
        <h1>区块 #{num(b.number)}</h1>
        <div className="nav-btns">
          {b.number > 0 && <Link className="btn" to={`/block/${b.number - 1}`}>← 上一块</Link>}
          <Link className="btn" to={`/block/${b.number + 1}`}>下一块 →</Link>
        </div>
      </div>
      <Card>
        <KV rows={[
          ['区块哈希', <><Hash value={b.hash} full /><Copy text={b.hash} /></>],
          ['父区块', b.number > 0 ? <Hash value={b.parentHash} to={`/block/${b.number - 1}`} full /> : '—'],
          ['时间', <>{dateTime(b.time)} <span className="muted">（{ago(b.time)}）</span></>],
          ['提议者', <Addr value={b.proposer} full />, '提议者对区块的 SLH-DSA 签名（seal）只在提议阶段校验，提交后不保存'],
          ['交易数', b.txCount],
          ['Gas', <>{num(b.gasUsed)} / {num(b.gasLimit)} <span className="muted">（{((b.gasUsed / b.gasLimit) * 100).toFixed(2)}%）</span></>],
          ['大小', bytes(b.size), '落盘大小：区块头 + 交易，不含封印与父块证书'],
          ['状态根', <Hash value={b.stateRoot} full />],
          ['本块提交证书', commitView, '签名者由下一个区块头的 parentSigners 永久记录；编号按当前验证者集合显示'],
          b.number > 0 && ['父块证书签名者', <Signers indexes={parentSignerIndexes} validators={vals} />, '本块区块头里的 parentSigners：谁签了父块的提交证书（用于计算验证者参与率）'],
        ]} />
      </Card>
      <Card title={`交易（${txs.length}）`}>
        <TxTable txs={txs} showBlock={false} />
      </Card>
    </>
  )
}
