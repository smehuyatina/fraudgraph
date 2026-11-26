import { Activity, ArrowRight } from 'lucide-react'
import { CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { Heading, Panel, PanelHeader, Problem, TxTable } from '../components/ui'
import { useData } from '../hooks/useData'
import { clock, colors, compact, dateTime, integer, levels, money } from '../services/api'
import type { Network, OverviewMetrics, Page, Transaction } from '../types'

const axisTick = { fill: 'var(--muted)', fontFamily: 'var(--font-mono)', fontSize: 11 }
const tooltipStyle = {
  background: 'var(--surface)',
  border: 'var(--rule)',
  borderRadius: 'var(--radius-control)',
  fontSize: 'var(--text-data)',
}

export function Overview({ version, network }: { version: string; network?: Network }) {
  const metrics = useData<OverviewMetrics>('/metrics', version)
  const tx = useData<Page<Transaction>>('/transactions?limit=7', version)
  const m = metrics.data
  const currencies = Object.entries(m?.volume_minor_by_currency || {}).sort(([a], [b]) => a.localeCompare(b))
  const number = (v: number | undefined) => v === undefined ? '—' : integer(v)
  const stats = [
    { label: 'Transactions', value: number(m?.total_transactions), meta: 'Total events received' },
    { label: 'Settled volume', value: currencies.length === 1 ? money(currencies[0][1], currencies[0][0], true) : currencies.length ? integer(currencies.length) + ' currencies' : m ? '$0' : '—', meta: currencies.map(([code, amount]) => money(amount, code, true) + ' ' + code).join(' · ') || 'Completed transactions' },
    { label: 'Active accounts', value: number(m?.active_accounts), meta: 'Observed in this dataset' },
    { label: 'Flagged accounts', value: number(m?.suspicious_accounts), meta: 'Medium risk or above' },
  ]
  const total = m?.active_accounts || 0
  const chart = m?.timeline || []
  const tps = network?.transactions_per_second ?? m?.transactions_per_second

  return <>
    <Heading title="Overview" subtitle="Transaction activity and risk signals across the network." actions={<a className="button primary" href="#simulation">Simulation controls <ArrowRight size={14} /></a>} />
    <Problem error={metrics.error || tx.error} />
    <dl className="panel kpi-strip" aria-label="Network metrics">{stats.map(({ label, value, meta }) => <div className="kpi" key={label}>
      <dt>{label}</dt><dd><span className="kpi-value">{value}</span><small title={meta}>{meta}</small></dd>
    </div>)}</dl>
    <div className="overview-grid">
      <Panel>
        <PanelHeader title="Transaction activity" detail="Event count by timestamp · UTC" action={<div className="rate"><b>{tps?.toFixed(1) ?? '—'}</b> TPS</div>} />
        <div className="timeline">
          {chart.length ? <ResponsiveContainer width="100%" height="100%">
            <LineChart data={chart} margin={{ top: 10, left: 0, right: 32, bottom: 0 }}>
              <CartesianGrid vertical={false} stroke="var(--divider)" />
              <XAxis dataKey="time" tickFormatter={clock} tick={axisTick} tickLine={false} axisLine={{ stroke: 'var(--border)' }} minTickGap={24} />
              <YAxis allowDecimals={false} tickFormatter={compact} tick={axisTick} tickLine={false} axisLine={false} width={40} />
              <Tooltip contentStyle={tooltipStyle} labelStyle={axisTick} labelFormatter={value => dateTime(String(value))} isAnimationActive={false} />
              <Line type="linear" dataKey="transactions" name="Transactions" stroke="var(--chart-primary)" strokeWidth={1.5} dot={chart.length === 1} isAnimationActive={false} />
              <Line type="linear" dataKey="flagged" name="Linked to findings" stroke="var(--chart-secondary)" strokeWidth={1.5} strokeDasharray="4 3" dot={chart.length === 1} isAnimationActive={false} />
            </LineChart>
          </ResponsiveContainer> : <div className="chart-empty"><Activity size={20} /><span>Waiting for transaction activity</span><a href="#simulation">Start a simulation</a></div>}
        </div>
        <div className="chart-legend"><span><i className="legend-mark line primary" />Transactions</span><span><i className="legend-mark line secondary" />Linked to findings</span></div>
      </Panel>
      <Panel className="risk-panel">
        <PanelHeader title="Risk distribution" detail="Accounts by current risk band" />
        <div className="risk-summary"><span>Total accounts</span><b>{number(m?.active_accounts)}</b></div>
        <dl className="risk-distribution">{levels.map(level => {
          const value = m?.risk_distribution[level] || 0
          return <div key={level}>
            <dt>{level.toLowerCase()}</dt>
            <dd><span className="risk-track" aria-hidden="true"><i style={{ background: colors[level], width: (total ? value / total * 100 : 0) + '%' }} /></span>
              <span className="mono">{m ? integer(value) : '—'}</span>
            </dd>
          </div>
        })}</dl>
        <div className="risk-footer"><span>Critical alerts</span><b className={m?.critical_alerts ? 'critical-text' : ''}>{number(m?.critical_alerts)}</b></div>
      </Panel>
    </div>
    <Panel><PanelHeader title="Recent transactions" detail="Latest events received by the ingestion service" action={<a className="button secondary" href="#transactions">View transactions <ArrowRight size={14} /></a>} /><TxTable rows={tx.data?.items || []} /></Panel>
  </>
}
