import { useState } from 'react'
import { Bar, BarChart, CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { useAPI } from '../api.js'
import { Card, Status, Tabs } from '../ui.jsx'
import { bytes, num } from '../format.js'
import { L } from '../i18n.js'
import { useTheme } from '../theme.js'

const css = (v) => getComputedStyle(document.documentElement).getPropertyValue(v).trim()

function label(t, hourly) {
  const d = new Date(t * 1000)
  const p = (n) => String(n).padStart(2, '0')
  return hourly ? `${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:00` : `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

function Chart({ title, data, dataKey, kind = 'bar', fmt = num, hourly }) {
  useTheme() // re-render with the new colours when the theme changes
  const accent = css('--accent') || '#2f6f5e'
  const grid = css('--border') || '#e1e5e1'
  const muted = css('--muted') || '#66716b'
  const axis = { stroke: muted, fontSize: 11, tickLine: false }
  const tip = {
    contentStyle: { background: css('--surface'), border: `1px solid ${grid}`, borderRadius: 8, fontSize: 12 },
    labelFormatter: (t) => label(t, hourly), formatter: (v) => [fmt(v), title],
  }
  const C = kind === 'bar' ? BarChart : LineChart
  return (
    <Card title={title}>
      <div className="chart">
        <ResponsiveContainer width="100%" height={220}>
          <C data={data} margin={{ top: 12, right: 18, bottom: 4, left: 4 }}>
            <CartesianGrid stroke={grid} vertical={false} />
            <XAxis dataKey="t" tickFormatter={(t) => label(t, hourly)} {...axis} minTickGap={24} />
            <YAxis tickFormatter={fmt} {...axis} width={64} />
            <Tooltip {...tip} cursor={{ fill: grid, opacity: 0.4 }} />
            {kind === 'bar'
              ? <Bar dataKey={dataKey} fill={accent} radius={[3, 3, 0, 0]} isAnimationActive={false} />
              : <Line dataKey={dataKey} stroke={accent} strokeWidth={2} dot={data.length < 3} isAnimationActive={false} />}
          </C>
        </ResponsiveContainer>
      </div>
    </Card>
  )
}

export default function Charts() {
  const [unit, setUnit] = useState('day')
  const st = useAPI(`/api/charts?unit=${unit}`, 60000)
  const hourly = unit === 'hour'
  return (
    <>
      <div className="title-row"><h1>{L('统计', 'Charts')}</h1></div>
      <Card><Tabs tabs={[['day', L('按天（最近 90 天）', 'Daily (last 90 days)')], ['hour', L('按小时（最近 72 小时）', 'Hourly (last 72 hours)')]]} active={unit} onChange={setUnit} /></Card>
      {!st.data ? <Status state={st} what={L('统计', 'charts')} /> : !st.data.points.length ? <p className="muted">{L('暂无数据', 'No data yet')}</p> : (
        <div className="grid2">
          <Chart title={L('交易数', 'Transactions')} data={st.data.points} dataKey="txs" hourly={hourly} />
          <Chart title={L('平均出块间隔（秒）', 'Avg block time (s)')} data={st.data.points} dataKey="avgBlockTime" kind="line" fmt={(v) => Number(v).toFixed(2)} hourly={hourly} />
          <Chart title={L('新地址', 'New addresses')} data={st.data.points} dataKey="newAddresses" hourly={hourly} />
          <Chart title={L('代币转账', 'Token transfers')} data={st.data.points} dataKey="tokenTransfers" hourly={hourly} />
          <Chart title={L('Gas 使用', 'Gas used')} data={st.data.points} dataKey="gasUsed" kind="line" hourly={hourly} />
          <Chart title={L('区块数据量', 'Block data size')} data={st.data.points} dataKey="size" kind="line" fmt={bytes} hourly={hourly} />
        </div>
      )}
    </>
  )
}
