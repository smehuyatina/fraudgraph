import { useState } from 'react'
import { Activity, Cable, Download, Gauge, Pause, Play, Radio, RotateCcw, Square, Upload } from 'lucide-react'
import { Heading, Panel, PanelHeader, Problem } from '../components/ui'
import { useData } from '../hooks/useData'
import { dateTime, human, integer, post } from '../services/api'
import type { Network as NetworkStats, SimulationConfig, SimulationState } from '../types'
import { defaultSimulation, importTransactions, loadDemoTransactions } from '../services/simulation'

const scenarios = [
  ['mixed', 'Mixed patterns'], ['normal', 'Normal traffic'], ['cycle', 'Circular transfers'], ['mule', 'Rapid intermediary'],
  ['structuring', 'Repeated small payments'], ['velocity', 'Velocity spike'], ['ring', 'Dense ring'],
]

export function Simulation({ version, refresh }: { version: string; refresh: () => void }) {
  const [config, setConfig] = useState<SimulationConfig>(defaultSimulation)
  const [file, setFile] = useState<File>()
  const [pending, setPending] = useState(false)
  const [message, setMessage] = useState('')
  const [error, setError] = useState<Error>()
  const sim = useData<SimulationState>('/simulation', version)
  const state = sim.data
  const status = state?.status || 'stopped'
  const active = status !== 'stopped'
  async function run(operation: () => Promise<void>) {
    setPending(true); setError(undefined); setMessage('')
    try { await operation(); refresh() } catch (error) { setError(error as Error) } finally { setPending(false) }
  }
  function control(action: string) {
    void run(async () => {
      await post('/simulation/' + action, action === 'start' ? config : undefined)
      setMessage(action === 'reset' ? 'The active dataset was cleared.' : 'Simulation state updated.')
    })
  }
  return <><Heading title="Simulation control" subtitle="Generate or import synthetic events through the TCP ingestion service." />
    <Problem error={error || sim.error || state?.error} />{message && <p className="success-message" role="status">{message}</p>}
    <div className="split"><Panel><PanelHeader title="Transaction generator" detail="Configure the next simulation run" />
      <form className="panel-body" onSubmit={e => { e.preventDefault(); control('start') }}>
        <div className="form-grid">
          <label>Scenario<select value={config.scenario} disabled={active} onChange={e => setConfig({ ...config, scenario: e.target.value })}>{scenarios.map(([id, name]) => <option key={id} value={id}>{name}</option>)}</select></label>
          <label>Accounts<input type="number" min="20" max="10000" required value={config.accounts || ''} disabled={active} onChange={e => setConfig({ ...config, accounts: Number(e.target.value) })} /></label>
          <label>Transactions per second<input type="number" min="1" max="250" required value={config.rate || ''} disabled={active} onChange={e => setConfig({ ...config, rate: Number(e.target.value) })} /></label>
          <label>Random seed<input type="number" required value={config.seed} disabled={active} onChange={e => setConfig({ ...config, seed: Number(e.target.value) })} /></label>
        </div>
        <div className="toolbar flush"><button className="button primary" disabled={active || pending}><Play size={15} />Start simulation</button>
          {status === 'running' && <button className="button secondary" type="button" disabled={pending} onClick={() => control('pause')}><Pause size={15} />Pause</button>}
          {status === 'paused' && <button className="button secondary" type="button" disabled={pending} onClick={() => control('resume')}><Play size={15} />Resume</button>}
          <button className="button secondary" type="button" disabled={!active || pending} onClick={() => control('stop')}><Square size={14} />Stop</button>
        </div>
      </form></Panel>
      <Panel><PanelHeader title="Run status" action={<span className={'chip ' + (active ? 'active-chip' : '')}>{status}</span>} />
        <div className="panel-body"><div className="score-number">{integer(state?.sent || 0)}</div><p className="muted">Acknowledged events in this run</p>
          {active && state && <p className="muted">Seed {state.config.seed} · {state.config.accounts} accounts · {state.config.rate} TPS</p>}
          <button className="button secondary" disabled={pending} onClick={() => { if (window.confirm('Clear transactions and alert statuses for the active dataset?')) control('reset') }}><RotateCcw size={15} />Reset dataset</button>
        </div>
      </Panel>
    </div>
    <Panel><PanelHeader title="Import transactions" detail="CSV or JSON · Up to 1,000 records and 1 MiB per import" />
      <div className="panel-body"><div className="toolbar flush">
        <input type="file" aria-label="Transaction file" accept=".csv,.json,text/csv,application/json" onChange={e => setFile(e.target.files?.[0])} />
        <button className="button primary" disabled={!file || pending} onClick={() => { if (file) void run(async () => setMessage(await importTransactions(file, file.name.toLowerCase().endsWith('.csv') ? 'csv' : 'json'))) }}><Upload size={15} />Import file</button>
        <button className="button secondary" disabled={pending} onClick={() => void run(async () => setMessage(await loadDemoTransactions()))}><Download size={15} />Load demo data</button>
      </div></div>
    </Panel>
  </>
}

export function Network({ data, version }: { data?: NetworkStats; version: string }) {
  const fallback = useData<NetworkStats>(data ? null : '/network', version)
  const n = data || fallback.data
  const last = n?.telemetry_received_at
  const healthy = Boolean(last && Date.now() - Date.parse(last) < 4000 && n?.telemetry.healthy)
  const format = (v?: number, unit = '') => v === undefined ? '—' : integer(v) + unit
  const groups = [
    { name: 'TCP ingestion', detail: 'Framed financial events with acknowledgements', icon: Cable, items: [
      ['Server', n?.tcp_listening === undefined ? '—' : n.tcp_listening ? 'Listening' : 'Stopped'], ['Listening port', n?.tcp_port?.toString() ?? '—'],
      ['Active connections', format(n?.tcp_connections)], ['Messages processed', format(n?.tcp_messages_received)],
      ['Accepted', format(n?.tcp_accepted)], ['Duplicates', format(n?.tcp_duplicates)],
      ['Rejected', format(n?.tcp_rejected)], ['Retry requested', format(n?.tcp_retries)],
    ] },
    { name: 'UDP telemetry', detail: 'Best-effort metrics with sequence tracking', icon: Radio, items: [
      ['Datagrams received', format(n?.udp_packets_received)], ['Missing sequences', format(n?.udp_missing)], ['Out-of-order packets', format(n?.udp_out_of_order)], ['Estimated packet loss', n ? n.udp_loss_percent.toFixed(2) + '%' : '—'],
    ] },
  ]
  return <><Heading title="Network monitor" subtitle="Inspect financial delivery and sequence-based telemetry from the running service." /><Problem error={fallback.error} />
    <div className="split">{groups.map(({ name, detail, icon: Icon, items }) => <Panel key={name}><PanelHeader title={name} detail={detail} action={<span className="stat-icon"><Icon size={18} /></span>} />
      <div className="panel-body"><dl className="facts">{items.map(([label, value]) => <div key={label}><dt>{label}</dt><dd className="mono">{value}</dd></div>)}</dl></div></Panel>)}</div>
    <Panel><PanelHeader title="Recent TCP events" detail="Latest 32 events from this server. Message outcomes are counted before the ACK is written." />
      {n?.tcp_events?.length ? <div className="table-scroll"><table><thead><tr><th>Time</th><th>Event</th><th>Transaction</th></tr></thead>
        <tbody>{n.tcp_events.map((event, i) => <tr key={event.at + ':' + i}><td><time dateTime={event.at}>{dateTime(event.at)}</time></td>
          <td className="network-event">{human(event.kind)}</td><td>{event.transaction_id && ['accepted', 'duplicate'].includes(event.kind)
            ? <a className="mono" href={'#transactions/' + encodeURIComponent(event.transaction_id)}>{event.transaction_id}</a>
            : event.transaction_id || '—'}</td></tr>)}</tbody></table></div>
        : <p className="panel-body muted">{n ? 'Send a transaction over TCP to see its outcome here.' : 'Waiting for network data…'}</p>}
    </Panel>
    <Panel><PanelHeader title="Processing activity"  detail={last ? <>Last telemetry · <time dateTime={last}>{dateTime(last)}</time></> : 'Waiting for telemetry'} action={<span className={'chip ' + (healthy ? 'active-chip' : '')}><Activity size={14} />{healthy ? 'Healthy' : 'Awaiting heartbeat'}</span>} />
      <div className="panel-body"><dl className="facts"><div><dt><Gauge size={14} /> Transactions per second</dt><dd className="mono">{n?.transactions_per_second.toFixed(2) ?? '—'}</dd></div>
        <div><dt>Average processing latency</dt><dd className="mono">{n?.committed ? n.processing_latency_ms.toFixed(3) + ' ms' : '—'}</dd></div>
        <div><dt>Network and protocol errors</dt><dd className="mono">{format(n?.network_errors)}</dd></div><div><dt>Active workers</dt><dd className="mono">{format(n?.active_workers)}</dd></div><div><dt>Queued events</dt><dd className="mono">{format(n?.queued)}</dd></div></dl></div>
    </Panel>
  </>
}

