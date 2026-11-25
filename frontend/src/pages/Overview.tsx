import { Activity, ArrowRight, CircleDollarSign, CircleDot, Database, ShieldAlert, Users } from 'lucide-react'
import { Area, AreaChart, CartesianGrid, Cell, Pie, PieChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { Heading, Panel, PanelHeader, Problem, TxTable } from '../components/ui'
import { useData } from '../hooks/useData'
import { clock, colors, compact, integer, levels, money } from '../services/api'
import type { Network, OverviewMetrics, Page, Transaction } from '../types'

export function Overview({ version, network }: { version: string; network?: Network }) {
  const metrics = useData<OverviewMetrics>('/metrics', version)
  const tx = useData<Page<Transaction>>('/transactions?limit=7', version)
  const m = metrics.data
  const currencies = Object.entries(m?.volume_minor_by_currency || {}).sort(([a], [b]) => a.localeCompare(b))
  const number = (v: number | undefined) => v === undefined ? '—' : integer(v)
  const stats = [
    { label: 'Transactions', icon: Database, value: number(m?.total_transactions), meta: 'Total events received' },
    { label: 'Settled volume', icon: CircleDollarSign, value: currencies.length === 1 ? money(currencies[0][1], currencies[0][0], true) : currencies.length ? integer(currencies.length) + ' currencies' : m ? '$0' : '—', meta: currencies.map(([code, amount]) => money(amount, code, true) + ' ' + code).join(' · ') || 'Completed transactions' },
    { label: 'Active accounts', icon: Users, value: number(m?.active_accounts), meta: 'Observed in this dataset' },
    { label: 'Flagged accounts', icon: ShieldAlert, value: number(m?.suspicious_accounts), meta: 'Medium risk or above' },
  ]
  const bands = levels.map(level => ({ level, value: m?.risk_distribution[level] || 0 }))
  const chart = m?.timeline.map(point => ({ ...point, time: clock(point.time) })) || []
  const tps = network?.transactions_per_second ?? m?.transactions_per_second
  return <>
    <Heading title="Overview" subtitle="Transaction activity and risk signals across the network." actions={<a className="button primary" href="#simulation"><CircleDot size={16} />Simulation controls</a>} />
    <Problem error={metrics.error || tx.error} />
    <div className="stats-grid">{stats.map(({ label, icon: Icon, value, meta }) => <Panel className="stat" key={label}>
      <div className="stat-top"><span>{label}</span><span className="stat-icon"><Icon size={17} strokeWidth={1.65} /></span></div>
      <strong>{value}</strong><small title={meta}>{meta}</small>
    </Panel>)}</div>
    <div className="overview-grid">
      <Panel><PanelHeader title="Transaction activity" detail="Event volume by timestamp · UTC" action={<div className="rate"><Activity size={15} /><b>{tps?.toFixed(1) ?? '—'}</b> TPS</div>} />
        <div className="chart-legend"><span><i className="legend-dot violet" />Transactions</span><span><i className="legend-dot orange" />Linked to findings</span></div>
        <div className="timeline">
          {chart.length ? <ResponsiveContainer width="100%" height="100%"><AreaChart data={chart} margin={{ top: 10, left: -20, right: 16, bottom: 0 }}>
            <CartesianGrid vertical={false} stroke="#282b36" strokeDasharray="4 4" /><XAxis dataKey="time" tick={{ fill: '#8e93a6', fontSize: 11 }} tickLine={false} axisLine={false} minTickGap={32} />
            <YAxis allowDecimals={false} tickFormatter={compact} tick={{ fill: '#8e93a6', fontSize: 11 }} tickLine={false} axisLine={false} />
            <Tooltip contentStyle={{ background: '#21242f', border: '1px solid #353949', borderRadius: 8 }} labelStyle={{ color: '#d8d9e5' }} />
            <Area type="monotone" dataKey="transactions" name="Transactions" stroke="#a599ff" fill="#9180f6" fillOpacity=".16" strokeWidth={2} isAnimationActive={false} />
            <Area type="monotone" dataKey="flagged" name="Linked to findings" stroke="#e6a36d" fill="#e6a36d" fillOpacity=".07" strokeWidth={1.5} isAnimationActive={false} />
          </AreaChart></ResponsiveContainer> : <div className="chart-empty"><Activity size={24} /> <span>Waiting for transaction activity</span><a href="#simulation">Start a simulation</a></div>}
        </div>
      </Panel>
      <Panel><PanelHeader title="Risk distribution" detail="Accounts by current risk band" />
        <div className="distribution"><div className="donut">
          <ResponsiveContainer width="100%" height="100%"><PieChart><Pie data={m?.active_accounts ? bands : [{ level: 'EMPTY', value: 1 }]} dataKey="value" nameKey="level" innerRadius="72%" outerRadius="95%" paddingAngle={m?.active_accounts ? 3 : 0} stroke="none" isAnimationActive={false} startAngle={90} endAngle={-270}>
            {m?.active_accounts ? bands.map(b => <Cell key={b.level} fill={colors[b.level]} />) : <Cell fill="#2b2e3a" />}
          </Pie></PieChart></ResponsiveContainer><div className="donut-label"><strong>{number(m?.active_accounts)}</strong><small>Accounts</small></div>
        </div><div className="distribution-legend">{bands.map(b => <div key={b.level}><i className="legend-dot" style={{ background: colors[b.level] }} /><span>{b.level.toLowerCase()}</span><b>{m ? integer(b.value) : '—'}</b></div>)}</div></div>
        <div className="risk-footer"><span><ShieldAlert size={15} /> Critical alerts</span><b className={m?.critical_alerts ? 'critical-text' : ''}>{number(m?.critical_alerts)}</b></div>
      </Panel>
    </div>
    <Panel><PanelHeader title="Recent transactions" detail="Latest events received by the ingestion service" action={<a className="button secondary" href="#transactions">View transactions <ArrowRight size={15} /></a>} /><TxTable rows={tx.data?.items || []} /></Panel>
  </>
}
