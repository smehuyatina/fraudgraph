import type { ReactNode } from 'react'
import { TriangleAlert, ChevronLeft, ChevronRight, Inbox } from 'lucide-react'
import { clock, dateTime, human, integer, money } from '../services/api'
import type { Finding, Level, Transaction } from '../types'

export function Panel({ children, className = '' }: { children: ReactNode; className?: string }) {
  return <section className={'panel ' + className}>{children}</section>
}
export function PanelHeader({ title, detail, action }: { title: string; detail?: string; action?: ReactNode }) {
  return <div className="panel-header"><div><h2>{title}</h2>{detail && <p>{detail}</p>}</div>{action}</div>
}
export function Heading({ title, subtitle, actions }: { title: string; subtitle: string; actions?: ReactNode }) {
  return <header className="page-heading"><div><h1>{title}</h1><p>{subtitle}</p></div>{actions && <div className="actions">{actions}</div>}</header>
}
export function Pill({ level }: { level: Level }) {
  return <span className={'pill ' + level.toLowerCase()}><span />{level.toLowerCase()}</span>
}
export function Empty({ children, icon = true }: { children: ReactNode; icon?: boolean }) {
  return <div className="empty">{icon && <Inbox size={20} aria-hidden />}{children}</div>
}
export function Problem({ error }: { error?: Error | string }) {
  return error ? <div className="problem" role="alert"><TriangleAlert size={16} />{typeof error === 'string' ? error : error.message}</div> : null
}
export function Pagination({ offset, total, limit, onChange }: { offset: number; total: number; limit: number; onChange: (n: number) => void }) {
  return <div className="pagination"><span>{total ? integer(Math.min(offset + 1, total)) + '–' + integer(Math.min(offset + limit, total)) : '0'} of {integer(total)}</span>
    <div className="actions"><button className="icon-button" aria-label="Previous page" disabled={!offset} onClick={() => onChange(Math.max(0, offset - limit))}><ChevronLeft size={16} /></button>
    <button className="icon-button" aria-label="Next page" disabled={offset + limit >= total} onClick={() => onChange(offset + limit)}><ChevronRight size={16} /></button></div>
  </div>
}
export function TxTable({ rows, detailed = false }: { rows: Transaction[]; detailed?: boolean }) {
  if (!rows.length) return <Empty>No transactions in this view.</Empty>
  return <div className="table-scroll"><table><thead><tr><th>Time <small>UTC</small></th>{detailed && <th>Transaction ID</th>}<th>Sender</th><th>Receiver</th><th className="numeric">Amount</th><th>Risk level</th>{detailed && <th>Status</th>}</tr></thead>
    <tbody>{rows.map(tx => <tr key={tx.id}><td><time className="mono" dateTime={tx.timestamp} title={dateTime(tx.timestamp)}>{clock(tx.timestamp)}</time></td>
      {detailed && <td><a className="mono" href={'#transactions/' + tx.id}>{tx.id}</a></td>}
      <td><a className="mono" href={'#accounts/' + tx.sender}>{tx.sender}</a></td><td><a className="mono" href={'#accounts/' + tx.receiver}>{tx.receiver}</a></td>
      <td className="numeric mono">{money(tx.amount_minor, tx.currency)} <small>{tx.currency}</small></td><td><Pill level={tx.risk_level} /></td>{detailed && <td className="status-cell">{tx.status}</td>}</tr>)}</tbody></table></div>
}
export function Evidence({ finding }: { finding: Finding }) {
  return <div className="evidence">
    <p>{finding.explanation}</p>
    <dl className="facts">{Object.entries(finding.evidence).map(([key, value]) => <div key={key}><dt>{human(key)}</dt><dd className="mono">{typeof value === 'number' ? Number(value.toPrecision(6)).toLocaleString('en-US') : typeof value === 'object' ? JSON.stringify(value) : String(value)}</dd></div>)}</dl>
    <div className="chips">{finding.transactions.map(id => <a className="chip mono" key={id} href={'#transactions/' + id}>{id}</a>)}</div>
  </div>
}
export function Volumes({ values }: { values: Record<string, number> }) {
  return <>{Object.entries(values).sort(([a], [b]) => a.localeCompare(b)).map(([currency, value]) => <div key={currency}>{money(value, currency)} <small>{currency}</small></div>)}</>
}
