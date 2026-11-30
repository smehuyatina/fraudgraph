import { useEffect, useRef, useState } from 'react'
import { ArrowRight, Download, Focus, Route } from 'lucide-react'
import { money } from '../services/api'
import type { DownloadFormat } from '../services/download'
import type { GraphNode, TraceOrder, TraceRequest, Transaction } from '../types'

function outgoingTransfers(edges: Transaction[]) {
  const outgoing = new Map<string, Transaction[]>()
  for (const edge of edges) {
    const transfers = outgoing.get(edge.sender) ?? []
    transfers.push(edge)
    outgoing.set(edge.sender, transfers)
  }
  return outgoing
}

export function findTransferPath(edges: Transaction[], source: string, target: string): Transaction[] | null {
  if (source === target) return null
  const outgoing = outgoingTransfers(edges)
  const visited = new Set([source])
  const previous = new Map<string, Transaction>()
  const queue = [source]
  for (let index = 0; index < queue.length; index++) {
    const account = queue[index]
    if (account === target) {
      const path: Transaction[] = []
      for (let step = previous.get(target); step; step = previous.get(step.sender)) {
        path.push(step)
      }
      return path.reverse()
    }
    for (const edge of outgoing.get(account) ?? []) {
      if (visited.has(edge.receiver)) continue
      visited.add(edge.receiver)
      previous.set(edge.receiver, edge)
      queue.push(edge.receiver)
    }
  }
  return null
}

function timestampNanoseconds(timestamp: string) {
  const milliseconds = Date.parse(timestamp)
  if (!Number.isFinite(milliseconds)) return undefined
  const fraction = /\.(\d{1,9})(?:Z|[+-]\d{2}:\d{2})$/i.exec(timestamp)?.[1] ?? ''
  return BigInt(milliseconds) * 1_000_000n + BigInt(fraction.padEnd(9, '0').slice(3))
}

type Arrival = { at?: bigint; path: Transaction[] }

export function findChronologicalPath(edges: Transaction[], source: string, target: string): Transaction[] | null {
  if (source === target) return null
  const outgoing = outgoingTransfers(edges)
  const timestamps = new Map(edges.map(edge => [edge.id, timestampNanoseconds(edge.timestamp)]))
  const earliest = new Map<string, bigint>()
  let frontier = new Map<string, Arrival>([[source, { path: [] }]])
  while (frontier.size > 0) {
    const next = new Map<string, Arrival>()
    for (const [account, arrival] of frontier) {
      for (const edge of outgoing.get(account) ?? []) {
        const time = timestamps.get(edge.id)
        if (edge.receiver === source || time === undefined || (arrival.at !== undefined && time <= arrival.at)) continue
        const previous = earliest.get(edge.receiver)
        // An earlier arrival found with at most this many hops allows every continuation.
        if (previous !== undefined && time >= previous) continue
        earliest.set(edge.receiver, time)
        next.set(edge.receiver, { at: time, path: [...arrival.path, edge] })
      }
    }
    const reached = next.get(target)
    if (reached) return reached.path
    frontier = next
  }
  return null
}

export function GraphTrace({ accounts, path, request, onTrace, onFit, onClear, onSelect, onExport }: {
  accounts: GraphNode[]
  path: Transaction[] | null | undefined
  request?: TraceRequest
  onTrace: (source: string, target: string, order: TraceOrder) => void
  onFit: () => void
  onClear: () => void
  onSelect: (id: string) => void
  onExport: (format: DownloadFormat) => void
}) {
  const [source, setSource] = useState(request?.source ?? '')
  const [target, setTarget] = useState(request?.target ?? '')
  const [order, setOrder] = useState<TraceOrder>(request?.order ?? 'directed')
  const panel = useRef<HTMLDetailsElement>(null)
  useEffect(() => {
    if (!request) return
    setSource(request.source)
    setTarget(request.target)
    setOrder(request.order)
    if (panel.current) panel.current.open = true
  }, [request])
  const hasSource = accounts.some(account => account.id === source)
  const hasTarget = accounts.some(account => account.id === target)
  const canTrace = source !== target && hasSource && hasTarget
  const chronological = request?.order === 'chronological'
  const options = accounts.map(account => <option key={account.id}>{account.id}</option>)
  return <details className="graph-trace" ref={panel}>
    <summary>Trace a directed path</summary>
    <form className="toolbar flush" onSubmit={event => {
      event.preventDefault()
      if (canTrace) onTrace(source, target, order)
    }}>
      <label className="graph-select">Start account<select value={source} onChange={event => setSource(event.target.value)}>
        {source && !hasSource && <option value={source} disabled>{source} · outside this view</option>}
        <option value="">Choose an account</option>{options}
      </select></label>
      <label className="graph-select">Destination account<select value={target} onChange={event => setTarget(event.target.value)}>
        {target && !hasTarget && <option value={target} disabled>{target} · outside this view</option>}
        <option value="">Choose an account</option>{options}
      </select></label>
      <label className="graph-select">Path order<select value={order} onChange={event => setOrder(event.target.value === 'chronological' ? 'chronological' : 'directed')}>
        <option value="directed">Direction only</option>
        <option value="chronological">Strict chronological order</option>
      </select></label>
      <button className="button secondary" disabled={!canTrace}><Route size={15} />Find path</button>
      {!!path?.length && <button type="button" className="button secondary" onClick={onFit}><Focus size={15} />Fit path</button>}
      {path !== undefined && <button type="button" className="button secondary" onClick={onClear}>Clear path</button>}
    </form>
    {path === null && <p className="graph-trace-result" role="status">
      {chronological ? 'No chronological path in the current view.' : 'No directed path in the current view.'}
    </p>}
    {path && <div className="graph-trace-result">
      <p role="status">{path.length === 1 ? '1 transfer' : `${path.length} transfers`} in the shortest {chronological ? 'chronological' : 'directed'} path.</p>
      <div className="actions graph-trace-exports">
        <button type="button" className="button secondary" onClick={() => onExport('json')}><Download size={15} />Export path JSON</button>
        <button type="button" className="button secondary" onClick={() => onExport('csv')}><Download size={15} />Export path CSV</button>
      </div>
      <ol aria-label="Transfers on the path">
        {path.map(edge => <li key={edge.id}><button type="button" onClick={() => onSelect(edge.id)}>
          <span className="graph-trace-endpoints mono">{edge.sender}<ArrowRight size={13} aria-hidden="true" />{edge.receiver}</span>
          <span className="mono">{edge.id}</span>
          <b>{money(edge.amount_minor, edge.currency)}</b>
          {chronological && <time dateTime={edge.timestamp}>{edge.timestamp}</time>}
        </button></li>)}
      </ol>
    </div>}
  </details>
}
