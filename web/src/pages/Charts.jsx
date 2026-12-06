import { useState } from 'react'
import { Bar, BarChart, CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { useAPI } from '../api.js'
import { Card, Status, Tabs } from '../ui.jsx'
import { bytes, num } from '../format.js'

const css = (v) => getComputedStyle(document.documentElement).getPropertyValue(v).trim()

function label(t, hourly) {
  const d = new Date(t * 1000)
  const p = (n) => String(n).padStart(2, '0')
  return hourly ? `${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:00` : `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

function Chart({ title, data, dataKey, kind = 'bar', fmt = num, hourly }) {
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
      <div className="title-row"><h1>统计</h1></div>
      <Card><Tabs tabs={[['day', '按天（最近 90 天）'], ['hour', '按小时（最近 72 小时）']]} active={unit} onChange={setUnit} /></Card>
      {!st.data ? <Status state={st} what="统计" /> : !st.data.points.length ? <p className="muted">暂无数据</p> : (
        <div className="grid2">
          <Chart title="交易数" data={st.data.points} dataKey="txs" hourly={hourly} />
          <Chart title="平均出块间隔（秒）" data={st.data.points} dataKey="avgBlockTime" kind="line" fmt={(v) => Number(v).toFixed(2)} hourly={hourly} />
          <Chart title="新地址" data={st.data.points} dataKey="newAddresses" hourly={hourly} />
          <Chart title="代币转账" data={st.data.points} dataKey="tokenTransfers" hourly={hourly} />
          <Chart title="Gas 使用" data={st.data.points} dataKey="gasUsed" kind="line" hourly={hourly} />
          <Chart title="区块数据量" data={st.data.points} dataKey="size" kind="line" fmt={bytes} hourly={hourly} />
        </div>
      )}
    </>
  )
}
