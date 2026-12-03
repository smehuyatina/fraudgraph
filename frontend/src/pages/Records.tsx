import { useState } from 'react'
import { ChevronRight, Search } from 'lucide-react'
import { Empty, Evidence, Heading, Pagination, Panel, PanelHeader, Problem, Severity, TxTable, Volumes, type TransactionSort } from '../components/ui'
import { useData } from '../hooks/useData'
import { dateTime, human, money, post, query } from '../services/api'
import type { Account, AccountDetails, Alert, Investigation, Page, Transaction } from '../types'

export function Transactions({ id, version }: { id: string; version: string }) {
  const [q, setQ] = useState('')
  const [status, setStatus] = useState('')
  const [sort, setSort] = useState<TransactionSort>('time')
  const [offset, setOffset] = useState(0)
  const list = useData<Page<Transaction>>(id ? null : '/transactions' + query({ q, status, sort, limit: 25, offset }), version)
  const detail = useData<Transaction>(id ? '/transactions/' + encodeURIComponent(id) : null, version)
  const tx = detail.data
  if (id) return <>
    <Heading title="Transaction details" subtitle={<span className="mono identifier">{id}</span>} actions={<a className="button secondary" href="#transactions">Transaction monitor</a>} />
    <Problem error={detail.error} />
    {tx && <Panel><PanelHeader className="amount-heading" title={money(tx.amount_minor, tx.currency)} detail={<time dateTime={tx.timestamp}>{dateTime(tx.timestamp)}</time>} action={<Severity level={tx.risk_level} />} />
      <div className="panel-body"><dl className="facts">
        <div><dt>Sender</dt><dd><a className="mono" href={'#accounts/' + tx.sender}>{tx.sender}</a></dd></div>
        <div><dt>Receiver</dt><dd><a className="mono" href={'#accounts/' + tx.receiver}>{tx.receiver}</a></dd></div>
        <div><dt>Status</dt><dd>{tx.status}</dd></div><div><dt>Type</dt><dd>{tx.type}</dd></div>
        <div><dt>Currency</dt><dd>{tx.currency}</dd></div><div><dt>Device</dt><dd className="mono">{tx.device_id}</dd></div>
        <div><dt>Route</dt><dd>{tx.source_country} to {tx.destination_country}</dd></div><div><dt>Endpoint risk</dt><dd>{tx.risk_points} / 100</dd></div>
      </dl><h3>Related alerts</h3><div className="chips">{tx.alert_ids?.length ? tx.alert_ids.map(a => <a key={a} className="chip mono" href={'#alerts/' + a}>{a}</a>) : <small>No linked alerts.</small>}</div></div>
    </Panel>}
  </>
  return <><Heading title="Transaction monitor" subtitle="Inspect and filter the live stream of payment events." /><Problem error={list.error} />
    <Panel><PanelHeader title="Transaction stream" detail="Search by transaction ID or account" />
      <div className="toolbar"><label className="search"><Search size={16} /><input aria-label="Search transactions" placeholder="Search transactions" value={q} onChange={e => { setQ(e.target.value); setOffset(0) }} /></label>
        <select aria-label="Transaction status" value={status} onChange={e => { setStatus(e.target.value); setOffset(0) }}><option value="">All statuses</option><option>settled</option><option>pending</option><option>failed</option></select>
        <select aria-label="Sort transactions" value={sort} onChange={e => { setSort(e.target.value as TransactionSort); setOffset(0) }}><option value="time">Newest first</option><option value="amount">Amount by currency</option><option value="risk">Highest risk</option></select>
      </div>
      <TxTable rows={list.data?.items || []} detailed sort={sort} /><Pagination offset={offset} total={list.data?.total || 0} limit={25} onChange={setOffset} />
    </Panel>
  </>
}

export function Alerts({ id, version, refresh }: { id: string; version: string; refresh: () => void }) {
  const [status, setStatus] = useState('')
  const [offset, setOffset] = useState(0)
  const [error, setError] = useState<Error>()
  const result = useData<Page<Alert>>(id ? '/alerts/' + encodeURIComponent(id) : '/alerts' + query({ status, offset, limit: 20 }), version)
  const change = async (id: string, status: string) => {
    try { await post('/alerts/' + id, { status }, 'PATCH'); setError(undefined); refresh() }
    catch (e) { setError(e as Error) }
  }
  return <><Heading title="Alerts center" subtitle="Review risk indicators, supporting evidence and investigation status." />
    <Problem error={result.error || error} />
    <Panel><PanelHeader title={id ? 'Alert evidence' : 'Detection queue'} detail="Indicators surfaced by the deterministic detection engine" action={id ? <a className="button secondary" href="#alerts">View all alerts</a> :
      <select aria-label="Alert status" value={status} onChange={e => { setStatus(e.target.value); setOffset(0) }}><option value="">All statuses</option><option>open</option><option>investigating</option><option>resolved</option></select>} />
      {!result.data?.items.length && <Empty>No alerts found.</Empty>}
      {result.data?.items.map(a => <details className="alert-row" key={a.id} open={id ? true : undefined}>
        <summary><ChevronRight size={14} aria-hidden="true" /><Severity level={a.severity} /><strong>{human(a.type)}</strong><span className="mono">{a.accounts.join(', ')}</span><small>{a.status}</small></summary>
        <div className="panel-body"><time className="alert-detected-at" dateTime={a.detected_at}>{dateTime(a.detected_at)}</time><Evidence finding={a} />
          <div className="toolbar flush"><select aria-label={'Status for ' + a.id} value={a.status} onChange={e => void change(a.id, e.target.value)}><option>open</option><option>investigating</option><option>resolved</option></select>
          {a.accounts.map(account => <a className="button secondary mono" key={account} href={'#accounts/' + account}>{account}</a>)}</div>
        </div>
      </details>)}
      {!id && <Pagination offset={offset} total={result.data?.total || 0} limit={20} onChange={setOffset} />}
    </Panel>
  </>
}

export function Accounts({ id, version }: { id: string; version: string }) {
  const [q, setQ] = useState('')
  const [offset, setOffset] = useState(0)
  const [question, setQuestion] = useState('')
  const [localAI, setLocalAI] = useState(false)
  const [report, setReport] = useState<Investigation>()
  const [reportError, setReportError] = useState<Error>()
  const [busy, setBusy] = useState(false)
  const list = useData<Page<Account>>(id ? null : '/accounts' + query({ q, limit: 25, offset }), version)
  const detail = useData<AccountDetails>(id ? '/accounts/' + encodeURIComponent(id) : null, version)
  const rows = useData<Page<Transaction>>(id ? '/accounts/' + encodeURIComponent(id) + '/transactions?limit=25&offset=' + offset : null, version)
  const d = detail.data
  async function investigate() {
    setBusy(true); setReport(undefined); setReportError(undefined)
    try { setReport(await post('/investigations', { account_id: id, question, use_ai: localAI })) }
    catch (e) { setReportError(e as Error) }
    finally { setBusy(false) }
  }
  if (!id) return <><Heading title="Account investigation" subtitle="Find an account by ID or review the accounts with the highest heuristic scores." /><Problem error={list.error} />
    <Panel><PanelHeader title="Accounts" /><div className="toolbar"><label className="search"><Search size={16} /><input aria-label="Search accounts" placeholder="Search accounts" value={q} onChange={e => { setQ(e.target.value); setOffset(0) }} /></label></div>
      {list.data?.items.length ? <div className="table-scroll"><table><thead><tr><th>Account</th><th className="numeric">Incoming</th><th className="numeric">Outgoing</th><th className="numeric">Counterparties</th><th>Risk</th></tr></thead><tbody>
        {list.data.items.map(a => <tr key={a.id}><td><a className="mono" href={'#accounts/' + a.id}>{a.id}</a></td><td className="numeric mono">{a.incoming}</td><td className="numeric mono">{a.outgoing}</td><td className="numeric mono">{a.counterparties}</td><td><Severity level={a.risk.level} /> <span className="mono">{a.risk.points}</span></td></tr>)}</tbody></table></div> : <Empty>No accounts found.</Empty>}
      <Pagination offset={offset} total={list.data?.total || 0} limit={25} onChange={setOffset} />
    </Panel>
  </>
  return <><Heading title={id} subtitle="Account investigation" actions={<><a className="button secondary" href="#accounts">All accounts</a><a className="button primary" href={'#graph/' + id}>Explore relationships</a></>} />
    <Problem error={detail.error || rows.error} />
    {d && <><div className="split"><Panel><PanelHeader title="Account profile" />
      <div className="panel-body"><dl className="facts"><div><dt>Incoming</dt><dd>{d.account.incoming}</dd></div><div><dt>Outgoing</dt><dd>{d.account.outgoing}</dd></div><div><dt>Counterparties</dt><dd>{d.account.counterparties}</dd></div><div><dt>Received volume</dt><dd className="mono volume"><Volumes values={d.incoming_minor_by_currency} /></dd></div><div><dt>Sent volume</dt><dd className="mono volume"><Volumes values={d.outgoing_minor_by_currency} /></dd></div></dl>
      <h3>Connected accounts</h3><div className="chips">{d.related_accounts.map(a => <a key={a} className="chip mono" href={'#accounts/' + a}>{a}</a>)}</div></div>
    </Panel><Panel><PanelHeader title="Risk breakdown" detail="Heuristic score from 0 to 100" action={<Severity level={d.account.risk.level} />} />
      <div className="panel-body"><div className="score-number">{d.account.risk.points}<small> / 100</small></div>
      {d.account.risk.features.length ? d.account.risk.features.map((f, i) => <div className="feature" key={i}><div><b>{human(f.name)}</b><p>{f.explanation}</p></div><strong>+{f.points}</strong></div>) : <p className="muted">No active risk contributions.</p>}</div>
    </Panel></div>
    <Panel><PanelHeader title="Detected patterns" />{d.detections.length ? d.detections.map(f => <details className="alert-row" key={f.id}><summary><ChevronRight size={14} aria-hidden="true" /><strong>{human(f.type)}</strong></summary><div className="panel-body"><Evidence finding={f} /></div></details>) : <Empty>No active findings for this account.</Empty>}</Panel>
    <Panel className="research-heading"><PanelHeader title="Investigation report" detail="Summarize the available evidence and review uncertainty." />
      <div className="panel-body"><div className="toolbar flush"><input aria-label="Investigation question" maxLength={512} placeholder="Optional investigation question" value={question} onChange={e => setQuestion(e.target.value)} /><label className="toggle"><input type="checkbox" checked={localAI} onChange={e => setLocalAI(e.target.checked)} />Use local AI</label><button className="button primary" disabled={busy} onClick={() => void investigate()}>{busy ? 'Collecting evidence…' : 'Generate report'}</button></div><Problem error={reportError} />
      {report && <div className="report"><span className="chip">{human(report.mode)}</span><p>{report.summary}</p>{report.limitations?.map(value => <p key={value} className="muted">{value}</p>)}{report.evidence.map(f => <details key={f.id}><summary>{human(f.type)} · {f.id}</summary><Evidence finding={f} /></details>)}<details className="agent-activity"><summary>Agent activity · {report.tool_calls?.filter(call => call.source === 'model').length ?? 0} model tool calls</summary>
        <p className="muted">Observable tool actions and results for this report.</p>
        {report.tool_calls?.map(call => <details key={call.source + ':' + call.name}>
          <summary>{human(call.name)} · {call.source === 'model' ? 'Model selected' : 'Rule-based report'} · {human(call.status)}</summary>
          {call.evidence !== undefined && call.evidence !== null && <pre>{JSON.stringify(call.evidence, null, 2)}</pre>}
        </details>)}
      </details></div>}</div>
    </Panel></>}
    <Panel><PanelHeader title="Transaction history" /><TxTable rows={rows.data?.items || []} detailed /><Pagination offset={offset} total={rows.data?.total || 0} limit={25} onChange={setOffset} /></Panel>
  </>
}
