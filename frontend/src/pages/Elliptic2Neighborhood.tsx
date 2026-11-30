import { useEffect, useState } from 'react'
import { api, integer, query } from '../services/api'

type Direction = 'outgoing' | 'incoming'
type IndexStatus =
  | { configured: false }
  | { configured: true; index: { rows: number; version: number; csv_crc32: string } }
type Neighborhood = {
  cluster: string
  direction: Direction
  offset: number
  next_offset?: number
  edges: { source: string; target: string; transaction_id: string }[]
}
const pageSize = 50

export default function Elliptic2Neighborhood({ view, initialCluster, lookupQuery }: {
  view: 'data-scanner' | 'blockchain-intelligence'; initialCluster: string; lookupQuery: string
}) {
  const params = new URLSearchParams(lookupQuery)
  const initialDirection = params.get('direction') === 'incoming' ? 'incoming' : 'outgoing'
  const initialOffset = params.get('offset') ?? '0'
  const [status, setStatus] = useState<IndexStatus>()
  const [cluster, setCluster] = useState(initialCluster)
  const [direction, setDirection] = useState<Direction>(initialDirection)
  const [result, setResult] = useState<Neighborhood>()
  const [busy, setBusy] = useState(false)
  const [issue, setIssue] = useState('')
  const [retry, setRetry] = useState(0)

  function lookupLink(id: string, flow: Direction, offset = 0) {
    return '#' + view + '/' + id + query({ direction: flow, offset: offset || undefined })
  }

  useEffect(() => {
    const request = new AbortController()
    const { signal } = request
    async function load() {
      setIssue('')
      setResult(undefined)
      setBusy(Boolean(initialCluster))
      try {
        const value = await api<IndexStatus>('/elliptic2/index', { signal })
        if (signal.aborted) return
        setStatus(value)
        if (!value.configured || !initialCluster) return
        const search = query({ cluster: initialCluster, direction: initialDirection, offset: initialOffset, limit: pageSize })
        const page = await api<Neighborhood>('/elliptic2/neighborhood' + search, { signal })
        if (!signal.aborted) setResult(page)
      } catch (error) {
        if (!signal.aborted) setIssue((error as Error).message)
      } finally {
        if (!signal.aborted) setBusy(false)
      }
    }
    void load()
    return () => request.abort()
  }, [initialCluster, initialDirection, initialOffset, retry])

  return <section className="panel dataset-panel" aria-labelledby="elliptic2-neighborhood-title">
    <h2 id="elliptic2-neighborhood-title">Elliptic2 background graph</h2>
    {issue && <p role="alert">{issue}</p>}
    {!status && !issue && <p>Checking for the local index…</p>}
    {status?.configured === false && <p className="muted">Local index is unavailable. Start FraudGraph with FG_ELLIPTIC2_INDEX to enable cluster lookup.</p>}
    {status?.configured && <>
      <p className="muted">Source <span className="mono">background_edges.csv</span> · {integer(status.index.rows)} indexed edges
        {' · index v'}{status.index.version} · CRC32 <span className="mono">{status.index.csv_crc32}</span></p>
      <form onSubmit={event => {
        event.preventDefault()
        const href = lookupLink(cluster, direction)
        if (location.hash === href) setRetry(value => value + 1)
        else location.hash = href
      }}>
        <div className="dataset-controls">
          <label>Cluster ID<input type="text" inputMode="numeric" pattern="[0-9]{1,20}" required value={cluster}
            title="Enter an unsigned decimal cluster ID" onChange={event => setCluster(event.target.value)} /></label>
          <label>Direction<select value={direction} onChange={event => setDirection(event.target.value as Direction)}>
            <option value="outgoing">Outgoing</option><option value="incoming">Incoming</option>
          </select></label>
        </div>
        <button className="button primary" disabled={busy}>Find edges</button>
      </form>
      <div aria-live="polite">
        {busy && <p>Loading edges…</p>}
        {result && <p>Cluster <span className="mono">{result.cluster}</span> · {result.direction} · {result.edges.length > 0
          ? `rows ${integer(result.offset + 1)}–${integer(result.offset + result.edges.length)}` : 'no indexed edges'}</p>}
      </div>
      {result && result.edges.length > 0 && <>
        <div className="table-scroll elliptic2-edges" tabIndex={0} role="region" aria-label="Scrollable neighborhood results">
          <table aria-label="Elliptic2 neighborhood edges">
            <thead><tr><th>Source cluster</th><th>Target cluster</th><th>Transaction ID</th></tr></thead>
            <tbody>{result.edges.map((edge, row) => <tr key={result.offset + row} className="mono">
              <td><a href={lookupLink(edge.source, 'outgoing')}
                title="Look up outgoing edges">{edge.source}</a></td>
              <td><a href={lookupLink(edge.target, 'incoming')}
                title="Look up incoming edges">{edge.target}</a></td>
              <td>{edge.transaction_id}</td>
            </tr>)}</tbody>
          </table>
        </div>
        <div className="actions">
          <button className="button" disabled={busy || result.offset === 0}
            onClick={() => { location.hash = lookupLink(result.cluster, result.direction, Math.max(0, result.offset - pageSize)) }}>Previous page</button>
          <button className="button" disabled={busy || result.next_offset === undefined}
            onClick={() => { if (result.next_offset !== undefined) location.hash = lookupLink(result.cluster, result.direction, result.next_offset) }}>Next page</button>
        </div>
      </>}
    </>}
  </section>
}
