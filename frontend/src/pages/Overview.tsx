import { useState } from 'react'
import { Activity, ArrowRight, Download, Network as GraphIcon, Play, Square } from 'lucide-react'
import { CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { Heading, Panel, PanelHeader, Problem, TxTable } from '../components/ui'
import { useData } from '../hooks/useData'
import { clock, colors, compact, dateTime, integer, levels, money, post } from '../services/api'
import { defaultSimulation, loadDemoTransactions } from '../services/simulation'
import type { Network, OverviewMetrics, Page, SimulationState, Transaction } from '../types'

const axisTick = { fill: 'var(--muted)', fontFamily: 'var(--font-mono)', fontSize: 11 }
const tooltipStyle = {
  background: 'var(--surface)',
  border: 'var(--rule)',
  borderRadius: 'var(--radius-control)',
  fontSize: 'var(--text-data)',
}

export function Overview({ version, auth, network, refresh }: { version: string; auth: number; network?: Network; refresh: () => void }) {
  const [pending, setPending] = useState(false)
  const [message, setMessage] = useState('')
  const [error, setError] = useState<Error>()
  const simulation = useData<SimulationState>('/simulation', version)
  const index = useData<{ configured: boolean }>('/elliptic2/index', auth)
  const active = simulation.data?.status === 'running' || simulation.data?.status === 'paused'

  async function run(action: 'load' | 'toggle') {
    setPending(true)
    setError(undefined)
    setMessage('')
    try {
      if (action === 'load') {
        setMessage(await loadDemoTransactions())
      } else {
        await post(active ? '/simulation/stop' : '/simulation/start', active ? undefined : defaultSimulation)
        setMessage(active ? 'Live simulation stopped.' : 'Live simulation started over TCP.')
      }
    } catch (issue) {
      setError(issue as Error)
    } finally {
      refresh()
      setPending(false)
    }
  }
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
    <Problem error={error || simulation.error || simulation.data?.error || metrics.error || tx.error} />
    <Panel className="overview-demo"><PanelHeader title="Demos" />
      <div className="panel-body toolbar flush">
        <button className="button primary" disabled={pending || active || !simulation.data} onClick={() => void run('load')}><Download size={15} />Load demo data</button>
        <button className="button secondary" disabled={pending || !simulation.data} onClick={() => void run('toggle')}>
          {active ? <><Square size={14} />Stop live simulation</> : <><Play size={15} />Start live simulation</>}
        </button>
        <a className="button secondary" href="#blockchain-intelligence/23650?direction=incoming"><GraphIcon size={15} />Open Elliptic2 demo</a>
        {index.data?.configured === false && <small className="muted">Elliptic2 requires a local index.</small>}
        {pending && <small role="status">Working…</small>}
        {message && <small role="status">{message}</small>}
      </div>
    </Panel>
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
          </ResponsiveContainer> : <div className="chart-empty"><Activity size={20} /><span>Waiting for transaction activity</span></div>}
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
