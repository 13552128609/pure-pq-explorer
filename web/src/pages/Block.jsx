import { Link, useParams } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Addr, Card, Copy, Hash, KV, Signers, Status, TxTable } from '../ui.jsx'
import { bytes, dateTime, ago, num } from '../format.js'
import { L } from '../i18n.js'

export default function Block() {
  const { id } = useParams()
  const st = useAPI(`/api/blocks/${id}`)
  if (!st.data) return <Status state={st} what={L('区块', 'block')} />
  const { block: b, txs, commit, parentSigners, epoch } = st.data
  let commitView
  if (commit.source === 'genesis') commitView = <span className="muted">{L('创世块没有提交证书', 'The genesis block has no commit certificate')}</span>
  else if (commit.source === 'pending') commitView = <span className="muted">{L('等待下一个区块记录签名者…', 'Waiting for the next block to record the signers…')}</span>
  else commitView = <Signers signers={commit.signers || []} />
  const certInfo = commit.source === 'genesis' ? null : commit.stored
    ? L(<>节点保存了完整证书：第 {commit.round} 轮，{commit.size?.toLocaleString()} 字节{commit.anchor ? '（锚点块，永久保留）' : '（链头，下一块后裁剪）'}</>,
      <>The node keeps the full certificate: round {commit.round}, {commit.size?.toLocaleString()} bytes{commit.anchor ? ' (anchor block, kept forever)' : ' (chain head, pruned after the next block)'}</>)
    : <span className="muted">{L('完整证书已裁剪（只保留锚点块：每 128 块与每个 epoch 末块）；签名者由下一块的区块头永久记录，区块本身由后续区块的 parentHash 链证明', 'Full certificate pruned (only anchor blocks keep it: every 128th block and each epoch\'s last block). The signers are recorded for good in the next block header, and the block itself is proven by the parentHash chain of later blocks.')}</span>
  return (
    <>
      <div className="title-row">
        <h1>{L('区块', 'Block')} #{num(b.number)}</h1>
        <div className="nav-btns">
          {b.number > 0 && <Link className="btn" to={`/block/${b.number - 1}`}>{L('← 上一块', '← Previous')}</Link>}
          <Link className="btn" to={`/block/${b.number + 1}`}>{L('下一块 →', 'Next →')}</Link>
        </div>
      </div>
      <Card>
        <KV rows={[
          [L('区块哈希', 'Block hash'), <><Hash value={b.hash} full /><Copy text={b.hash} /></>],
          [L('父区块', 'Parent block'), b.number > 0 ? <Hash value={b.parentHash} to={`/block/${b.number - 1}`} full /> : '—'],
          [L('时间', 'Time'), <>{dateTime(b.time)} <span className="muted">({ago(b.time)})</span></>],
          [L('提议者', 'Proposer'), <Addr value={b.proposer} full />, L('提议者对区块的 SLH-DSA 签名（seal）只在提议阶段校验，提交后不保存', 'The proposer\'s SLH-DSA signature on the block (seal) is checked only while proposing and is not stored after commit')],
          [L('交易数', 'Transactions'), b.txCount],
          ['Gas', <>{num(b.gasUsed)} / {num(b.gasLimit)} <span className="muted">({((b.gasUsed / b.gasLimit) * 100).toFixed(2)}%)</span></>],
          [L('大小', 'Size'), bytes(b.size), L('落盘大小：区块头 + 交易，不含封印与父块证书', 'Stored size: header + transactions, without the seal and the parent certificate')],
          [L('状态根', 'State root'), <Hash value={b.stateRoot} full />],
          ['epoch', <Link to={`/epoch/${epoch}`}>{epoch}</Link>],
          [L('本块提交证书', 'Commit certificate'), commitView, L('签名者由下一个区块头的 parentSigners 永久记录；编号对应本块所在 epoch 的验证者集合', 'The signers are recorded for good in the next block header (parentSigners); indexes refer to the validator set of this block\'s epoch')],
          certInfo && [L('证书', 'Certificate'), certInfo],
          b.number > 0 && [L('父块证书签名者', 'Parent certificate signers'), <Signers signers={parentSigners} />, L('本块区块头里的 parentSigners：谁签了父块的提交证书（用于计算验证者参与率）', 'parentSigners in this block header: who signed the parent block\'s commit certificate (used for validator participation)')],
        ]} />
      </Card>
      <Card title={L(`交易（${txs.length}）`, `Transactions (${txs.length})`)}>
        <TxTable txs={txs} showBlock={false} />
      </Card>
    </>
  )
}
