import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Addr, Card, Copy, Hash, KV, Status, StatusBadge, TransferTable } from '../ui.jsx'
import { bytes, dateTime, ago, formatCoin, formatGwei, num, KIND } from '../format.js'

const SIG_VERIFY_GAS = 3000

function Input({ hex }) {
  const [open, setOpen] = useState(false)
  if (!hex || hex === '0x') return <span className="muted">无</span>
  const size = (hex.length - 2) / 2
  return (
    <div>
      <button type="button" className="link" onClick={() => setOpen(!open)}>{open ? '收起' : `显示（${bytes(size)}）`}</button>
      {open && <pre className="hex">{hex}</pre>}
    </div>
  )
}

export default function Tx() {
  const { hash } = useParams()
  const st = useAPI(`/api/txs/${hash}`)
  if (!st.data) return <Status state={st} what="交易" />
  const { tx: t, logs, input, publicKey, tokenTransfers } = st.data
  const fee = (BigInt(t.gasPrice) * BigInt(t.gasUsed)).toString()
  return (
    <>
      <div className="title-row"><h1>交易详情</h1></div>
      <Card>
        <KV rows={[
          ['交易哈希', <><Hash value={t.hash} full /><Copy text={t.hash} /></>],
          ['状态', <StatusBadge status={t.status} />],
          ['类型', KIND[t.kind] || t.kind],
          ['区块', <><Link to={`/block/${t.block}`}>{num(t.block)}</Link> <span className="muted">第 {t.index} 笔 · 已最终确定</span></>],
          ['时间', <>{dateTime(t.time)} <span className="muted">（{ago(t.time)}）</span></>],
          ['发送方', <Addr value={t.from} full />],
          ['接收方', t.to ? <Addr value={t.to} full /> : <>合约创建 {t.contractAddress && <Addr value={t.contractAddress} full />}</>],
          ['金额', <span className="mono">{formatCoin(t.value, 18)} PQC</span>],
          ['手续费', <span className="mono">{formatCoin(fee, 18)} PQC</span>],
          ['Gas', <>{num(t.gasUsed)} / {num(t.gas)} <span className="muted">· 价格 {formatGwei(t.gasPrice)} Gwei</span></>],
          ['Nonce', t.nonce],
        ]} />
      </Card>
      {!!tokenTransfers?.length && <Card title={`代币转账（${tokenTransfers.length}）`}><TransferTable transfers={tokenTransfers} /></Card>}
      <Card title="抗量子签名">
        <KV rows={[
          ['签名算法', <span className="alg lg">{t.sigAlg}</span>, 'NIST FIPS 205 无状态哈希签名；128s 用于用户（签名小、签得慢），128f 用于验证者'],
          ['签名大小', bytes(t.sigSize)],
          ['公钥', <><span className="muted">{t.pubKeySize} 字节 </span>{publicKey && <Hash value={publicKey} />}</>, '地址 = SHAKE256("PQCHAIN/ADDR/v1" ‖ 算法 ‖ 公钥) 的后 20 字节'],
          ['交易大小', bytes(t.size)],
          ['验签附加费', `${num(SIG_VERIFY_GAS)} gas（已含在 Gas 中）`, '每笔交易在以太坊固有 gas 之外加收 3000 gas，覆盖节点验签开销'],
        ]} />
      </Card>
      <Card title="输入数据"><div className="pad"><Input hex={input} /></div></Card>
      <Card title={`事件日志（${logs?.length ?? t.logCount}）`}>
        {!logs?.length ? <p className="muted pad">无</p> : (
          <ol className="logs">
            {logs.map((l) => (
              <li key={l.logIndex}>
                <div><span className="muted">合约</span> <Addr value={l.address} full /></div>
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
