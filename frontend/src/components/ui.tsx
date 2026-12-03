import type { ReactNode } from 'react'
import { ArrowDown, ChevronLeft, ChevronRight, Inbox, ListOrdered, TriangleAlert } from 'lucide-react'
import { clock, dateTime, human, integer, money } from '../services/api'
import type { Finding, Level, Transaction } from '../types'

export function Panel({ children, className = '' }: { children: ReactNode; className?: string }) {
  return <section className={'panel ' + className}>{children}</section>
}
export function PanelHeader({ title, detail, action, className = '' }: { title: string; detail?: ReactNode; action?: ReactNode; className?: string }) {
  return <div className={'panel-header ' + className}><div><h2>{title}</h2>{detail && <p>{detail}</p>}</div>{action}</div>
}
export function Heading({ title, subtitle, actions, research = false }: { title: string; subtitle: ReactNode; actions?: ReactNode; research?: boolean }) {
  return <header className={research ? 'page-heading research-heading' : 'page-heading'}><div><h1>{title}</h1><p>{subtitle}</p></div>{actions && <div className="actions">{actions}</div>}</header>
}
export function Severity({ level }: { level: Level }) {
  return <span className={'severity ' + level.toLowerCase()}><i aria-hidden="true" />{level.toLowerCase()}</span>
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
export type TransactionSort = 'time' | 'amount' | 'risk'

export function TxTable({ rows, detailed = false, sort = 'time' }: { rows: Transaction[]; detailed?: boolean; sort?: TransactionSort }) {
  if (!rows.length) return <Empty>No transactions in this view.</Empty>
  return <div className={detailed ? 'table-scroll stream-table' : 'table-scroll'} role="region" aria-label="Transaction records" tabIndex={0}><table><thead><tr>
    <th scope="col" aria-sort={sort === 'time' ? 'descending' : undefined}>Time <small>UTC</small>{sort === 'time' && <ArrowDown className="sort-indicator" size={12} aria-hidden="true" />}</th>
    {detailed && <th scope="col">Transaction ID</th>}<th scope="col">Sender</th><th scope="col">Receiver</th>
    <th scope="col" className="numeric" aria-sort={sort === 'amount' ? 'other' : undefined} title={sort === 'amount' ? 'Grouped by currency, highest amount first' : undefined}>
      Amount{sort === 'amount' && <ListOrdered className="sort-indicator" size={12} aria-hidden="true" />}
    </th>
    <th scope="col" aria-sort={sort === 'risk' ? 'descending' : undefined} title={sort === 'risk' ? 'Highest heuristic risk score first' : undefined}>
      Risk level{sort === 'risk' && <ArrowDown className="sort-indicator" size={12} aria-hidden="true" />}
    </th>
    {detailed && <th scope="col">Status</th>}
    </tr></thead>
    <tbody>{rows.map(tx => <tr key={tx.id}><td><time className="mono" dateTime={tx.timestamp} title={dateTime(tx.timestamp)}>{clock(tx.timestamp)}</time></td>
      {detailed && <td><a className="mono" href={'#transactions/' + tx.id}>{tx.id}</a></td>}
      <td><a className="mono" href={'#accounts/' + tx.sender}>{tx.sender}</a></td><td><a className="mono" href={'#accounts/' + tx.receiver}>{tx.receiver}</a></td>
      <td className="numeric mono">{money(tx.amount_minor, tx.currency)} <small>{tx.currency}</small></td><td><Severity level={tx.risk_level} /></td>{detailed && <td className="status-cell">{tx.status}</td>}</tr>)}</tbody></table></div>
}
const findingRisks = new Map([
  ['circular_flow', 'A transfer loop can make the source or purpose of funds harder to trace. Check whether each leg had a legitimate reason.'],
  ['rapid_intermediary', 'An account that quickly forwards funds from several senders could be used as a pass-through for stolen or illicit funds. Check who supplied the funds and who received them.'],
  ['repeated_small_payments', 'A large amount may have been split into smaller transfers to attract less attention. Review the combined amount and the purpose of the payments.'],
  ['velocity_spike', 'An unusual burst of outgoing transfers can indicate an account takeover or an attempt to move funds before a hold. Compare the burst with the account’s normal activity.'],
  ['dense_ring', 'A group that frequently transfers funds within itself could be coordinating to hide who ultimately benefits. Check the links between the accounts and the purpose of the transfers.'],
])

export function Evidence({ finding }: { finding: Finding }) {
  return <div className="evidence">
    <dl className="finding-explanation">
      <div><dt>What was detected</dt><dd>{finding.explanation}</dd></div>
      <div><dt>Why it matters</dt><dd>{findingRisks.get(finding.type) ??
        'Review the attached evidence and the purpose of the transfers to assess the risk.'}</dd></div>
    </dl>
    <dl className="facts"><div><dt>Rule</dt><dd>{human(finding.type)}</dd></div>
      <div><dt>Rule risk points</dt><dd>+{finding.risk_contribution}</dd></div></dl>
    <p className="finding-note">This pattern calls for review. Confirm the context before drawing a conclusion.</p>
    <h3>Measurements and rule thresholds</h3>
    <dl className="facts">{Object.entries(finding.evidence).map(([key, value]) => <div key={key}><dt>{human(key)}</dt><dd className="mono">{typeof value === 'number' ? Number(value.toPrecision(6)).toLocaleString('en-US') : typeof value === 'object' ? JSON.stringify(value) : String(value)}</dd></div>)}</dl>
    <h3>Triggering transactions</h3>
    <div className="chips">{finding.transactions.map(id => <a className="chip mono" key={id} href={'#transactions/' + id}>{id}</a>)}</div>
  </div>
}
export function Volumes({ values }: { values: Record<string, number> }) {
  return <>{Object.entries(values).sort(([a], [b]) => a.localeCompare(b)).map(([currency, value]) => <div key={currency}>{money(value, currency)} <small>{currency}</small></div>)}</>
}
