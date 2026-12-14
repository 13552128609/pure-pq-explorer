import { useSearchParams } from 'react-router-dom'
import { useAPI } from '../api.js'
import { Card, Pager, Status, TxTable } from '../ui.jsx'
import { L } from '../i18n.js'

export default function Txs() {
  const [sp, setSp] = useSearchParams()
  const before = sp.get('before')
  const st = useAPI(`/api/txs?limit=25${before ? `&before=${before}` : ''}`, before ? 0 : 5000)
  if (!st.data) return <Status state={st} what={L('交易', 'transaction')} />
  return (
    <Card title={L('交易', 'Transactions')}>
      <TxTable txs={st.data.txs} />
      <Pager atFirst={!before} hasNext={!!st.data.next} onFirst={() => setSp({})} onNext={() => setSp({ before: st.data.next })} />
    </Card>
  )
}
