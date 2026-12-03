import { useEffect, useState } from 'react'
import { Heading } from '../components/ui'
import { api, integer, query } from '../services/api'
import Elliptic2Graph, { type IndexedEdge } from './Elliptic2Graph'

type Direction = 'outgoing' | 'incoming'
type LookupDirection = Direction | 'both'
type IndexStatus =
  | { configured: false }
  | { configured: true; index: { rows: number; version: number; csv_crc32: string } }
type Neighborhood = {
  cluster: string
  direction: Direction
  offset: number
  next_offset?: number
  edges: IndexedEdge[]
}
const pageSize = 50

export function Elliptic2Explorer({ cluster, lookupQuery, auth }: { cluster: string; lookupQuery: string; auth: number }) {
  return <>
    <Heading title="Graph explorer" subtitle="Explore indexed Elliptic2 connections by cluster." actions={<a className="button secondary" href="#graph">Transaction graph</a>} />
    <Elliptic2Neighborhood key={auth + ':' + cluster + '?' + lookupQuery} view="graph" initialCluster={cluster} lookupQuery={lookupQuery} />
  </>
}

export default function Elliptic2Neighborhood({ view, initialCluster, lookupQuery }: {
  view: 'data-scanner' | 'blockchain-intelligence' | 'graph'; initialCluster: string; lookupQuery: string
}) {
  const params = new URLSearchParams(lookupQuery)
  const explorer = view === 'graph'
  const demo = view !== 'data-scanner' && !initialCluster
  const lookupCluster = demo ? '23650' : initialCluster
  const requestedDirection = params.get('direction')
  const initialDirection: LookupDirection = explorer && (requestedDirection === 'both' || !requestedDirection) ? 'both'
    : requestedDirection === 'incoming' || (demo && !requestedDirection) ? 'incoming' : 'outgoing'
  const initialOffset = params.get('offset') ?? '0'
  const [status, setStatus] = useState<IndexStatus>()
  const [cluster, setCluster] = useState(lookupCluster)
  const [direction, setDirection] = useState<LookupDirection>(initialDirection)
  const [result, setResult] = useState<{ pages: Neighborhood[]; edges: IndexedEdge[]; offset: number; next: boolean }>()
  const [busy, setBusy] = useState(Boolean(lookupCluster))
  const [issue, setIssue] = useState('')
  const [retry, setRetry] = useState(0)

  function lookupLink(id: string, flow: LookupDirection, offset = 0) {
    return '#' + view + '/' + id + query({ dataset: explorer ? 'elliptic2' : undefined, direction: flow, offset: offset || undefined })
  }

  useEffect(() => {
    const request = new AbortController()
    const { signal } = request
    async function load() {
      setIssue('')
      setResult(undefined)
      setBusy(Boolean(lookupCluster))
      try {
        const value = await api<IndexStatus>('/elliptic2/index', { signal })
        if (signal.aborted) return
        setStatus(value)
        if (!value.configured || !lookupCluster) return
        const directions: Direction[] = initialDirection === 'both' ? ['incoming', 'outgoing'] : [initialDirection]
        const pages = await Promise.all(directions.map(direction => {
          const search = query({ cluster: lookupCluster, direction, offset: initialOffset, limit: pageSize })
          return api<Neighborhood>('/elliptic2/neighborhood' + search, { signal })
        }))
        const edges = pages.flatMap(page => page.edges)
        if (!signal.aborted) setResult({ pages, edges, offset: pages[0].offset,
          next: pages.some(page => page.next_offset !== undefined) })
      } catch (error) {
        if (!signal.aborted) setIssue((error as Error).message)
      } finally {
        if (!signal.aborted) setBusy(false)
      }
    }
    void load()
    return () => request.abort()
  }, [lookupCluster, initialDirection, initialOffset, retry])

  const form = <form onSubmit={event => {
    event.preventDefault()
    const href = lookupLink(cluster, direction)
    if (location.hash === href) setRetry(value => value + 1)
    else location.hash = href
  }}>
    <div className="dataset-controls">
      <label>Cluster ID<input type="text" inputMode="numeric" pattern="[0-9]{1,20}" required value={cluster}
        title="Enter an unsigned decimal cluster ID" onChange={event => setCluster(event.target.value)} /></label>
      <label>Direction<select value={direction} onChange={event => setDirection(event.target.value as LookupDirection)}>
        {explorer && <option value="both">Both directions</option>}
        <option value="outgoing">Outgoing</option><option value="incoming">Incoming</option>
      </select></label>
    </div>
    <button className="button primary" disabled={busy}>Find edges</button>
  </form>

  return <section className="panel dataset-panel" aria-labelledby="elliptic2-neighborhood-title">
    <h2 id="elliptic2-neighborhood-title">Elliptic2 background graph</h2>
    {issue && <p role="alert">{issue}</p>}
    {!status && !issue && <p>{lookupCluster ? 'Loading Elliptic2 records…' : 'Checking for the local index…'}</p>}
    {status?.configured === false && <p className="muted">Local index is unavailable. Start FraudGraph with FG_ELLIPTIC2_INDEX to enable cluster lookup.</p>}
    {status?.configured && <>
      <p className="muted">Source <span className="mono">background_edges.csv</span> · {integer(status.index.rows)} indexed edges
        {' · index v'}{status.index.version} · CRC32 <span className="mono">{status.index.csv_crc32}</span></p>
      {explorer && form}
      {explorer && initialDirection === 'both' && <p className="muted">Up to 50 records per direction on each page. A self-loop can appear in both directions.</p>}
      <div aria-live="polite">
        {busy && <p>Loading edges…</p>}
        {result?.pages.map(page => <p key={page.direction}>Cluster <span className="mono">{page.cluster}</span> · {page.direction} · {page.edges.length > 0
          ? `rows ${integer(page.offset + 1)}–${integer(page.offset + page.edges.length)}` : page.offset ? 'no rows on this page' : 'no indexed edges'}</p>)}
      </div>
      {result && result.edges.length > 0 && <>
        <Elliptic2Graph key={lookupCluster + initialDirection + result.offset} cluster={lookupCluster} edges={result.edges} lookupLink={lookupLink} />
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
      </>}
      {result && (result.edges.length > 0 || result.offset > 0) && <div className="actions">
          <button className="button" disabled={busy || result.offset === 0}
            onClick={() => { location.hash = lookupLink(lookupCluster, initialDirection, Math.max(0, result.offset - pageSize)) }}>Previous page</button>
          <button className="button" disabled={busy || !result.next}
            onClick={() => { if (result.next) location.hash = lookupLink(lookupCluster, initialDirection, result.offset + pageSize) }}>Next page</button>
        </div>}
      {!explorer && form}
    </>}
  </section>
}
