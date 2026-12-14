import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Addr, Card, Copy, Hash, KV, Status, StatusBadge, TransferTable } from '../ui.jsx'
import { bytes, dateTime, ago, formatCoin, formatGwei, num, kindName } from '../format.js'
import { L } from '../i18n.js'

const SIG_VERIFY_GAS = 3000

// HexToggle shows a long hex blob on demand.
function HexToggle({ hex, copy }) {
  const [open, setOpen] = useState(false)
  if (!hex || hex === '0x') return <span className="muted">{L('无', 'None')}</span>
  const size = (hex.length - 2) / 2
  return (
    <div>
      <button type="button" className="link" onClick={() => setOpen(!open)}>{open ? L('收起', 'Hide') : L(`显示（${bytes(size)}）`, `Show (${bytes(size)})`)}</button>
      {copy && <Copy text={hex} />}
      {open && <pre className="hex">{hex}</pre>}
    </div>
  )
}

export default function Tx() {
  const { hash } = useParams()
  const st = useAPI(`/api/txs/${hash}`)
  if (!st.data) return <Status state={st} what={L('交易', 'transaction')} />
  const { tx: t, logs, input, publicKey, signature, tokenTransfers } = st.data
  const fee = (BigInt(t.gasPrice) * BigInt(t.gasUsed)).toString()
  return (
    <>
      <div className="title-row"><h1>{L('交易详情', 'Transaction details')}</h1></div>
      <Card>
        <KV rows={[
          [L('交易哈希', 'Tx hash'), <><Hash value={t.hash} full /><Copy text={t.hash} /></>],
          [L('状态', 'Status'), <StatusBadge status={t.status} />],
          [L('类型', 'Type'), kindName(t.kind)],
          [L('区块', 'Block'), <><Link to={`/block/${t.block}`}>{num(t.block)}</Link> <span className="muted">{L(`第 ${t.index} 笔 · 已最终确定`, `index ${t.index} · final`)}</span></>],
          [L('时间', 'Time'), <>{dateTime(t.time)} <span className="muted">({ago(t.time)})</span></>],
          [L('发送方', 'From'), <Addr value={t.from} full />],
          [L('接收方', 'To'), t.to ? <Addr value={t.to} full /> : <>{L('合约创建', 'Contract creation')} {t.contractAddress && <Addr value={t.contractAddress} full />}</>],
          [L('金额', 'Value'), <span className="mono">{formatCoin(t.value, 18)} PQC</span>],
          [L('手续费', 'Fee'), <span className="mono">{formatCoin(fee, 18)} PQC</span>],
          ['Gas', <>{num(t.gasUsed)} / {num(t.gas)} <span className="muted">· {L('价格', 'price')} {formatGwei(t.gasPrice)} Gwei</span></>],
          ['Nonce', t.nonce],
        ]} />
      </Card>
      {!!tokenTransfers?.length && <Card title={L(`代币转账（${tokenTransfers.length}）`, `Token transfers (${tokenTransfers.length})`)}><TransferTable transfers={tokenTransfers} /></Card>}
      <Card title={L('抗量子签名', 'Post-quantum signature')}>
        <KV rows={[
          [L('签名算法', 'Algorithm'), <span className="alg lg">{t.sigAlg}</span>, L('NIST FIPS 205 无状态哈希签名；128s 用于用户（签名小、签得慢），128f 用于验证者', 'NIST FIPS 205 stateless hash-based signature; 128s for users (small signatures, slow signing), 128f for validators')],
          [L('签名', 'Signature'), signature
            ? <HexToggle hex={signature} copy />
            : <>{bytes(t.sigSize)} <span className="muted">{L('（节点未返回签名内容，需升级 pqnode）', '(the node does not return the signature; upgrade pqnode)')}</span></>,
            L(`${bytes(t.sigSize)}；发送方对交易内容的 SLH-DSA 签名，每个节点都会验证`, `${bytes(t.sigSize)}; the sender's SLH-DSA signature over the transaction, verified by every node`)],
          [L('公钥', 'Public key'), publicKey
            ? <><span className="mono break">{publicKey}</span><Copy text={publicKey} /></>
            : <span className="muted">{L(`${t.pubKeySize} 字节`, `${t.pubKeySize} bytes`)}</span>,
            L(`${t.pubKeySize} 字节（SLH-DSA-128 公钥 = 16 字节 PK.seed + 16 字节 PK.root）。地址 = SHAKE256("PQCHAIN/ADDR/v1" ‖ 算法 ‖ 公钥) 的后 20 字节`, `${t.pubKeySize} bytes (SLH-DSA-128 public key = 16-byte PK.seed + 16-byte PK.root). Address = last 20 bytes of SHAKE256("PQCHAIN/ADDR/v1" ‖ algorithm ‖ public key)`)],
          [L('交易大小', 'Tx size'), bytes(t.size)],
          [L('验签附加费', 'Signature surcharge'), L(`${num(SIG_VERIFY_GAS)} gas（已含在 Gas 中）`, `${num(SIG_VERIFY_GAS)} gas (included in Gas)`), L('每笔交易在以太坊固有 gas 之外加收 3000 gas，覆盖节点验签开销', 'Each transaction pays 3000 gas on top of Ethereum intrinsic gas to cover signature verification on nodes')],
        ]} />
      </Card>
      <Card title={L('输入数据', 'Input data')}><div className="pad"><HexToggle hex={input} /></div></Card>
      <Card title={L(`事件日志（${logs?.length ?? t.logCount}）`, `Event logs (${logs?.length ?? t.logCount})`)}>
        {!logs?.length ? <p className="muted pad">{L('无', 'None')}</p> : (
          <ol className="logs">
            {logs.map((l) => (
              <li key={l.logIndex}>
                <div><span className="muted">{L('合约', 'Contract')}</span> <Addr value={l.address} full /></div>
                {l.topics.map((tp, i) => <div key={i} className="mono small"><span className="muted">topic{i}</span> {tp}</div>)}
                {l.data && l.data !== '0x' && <div className="mono small break"><span className="muted">data</span> {l.data}</div>}
              </li>
            ))}
          </ol>
        )}
      </Card>
    </>
  )
}
