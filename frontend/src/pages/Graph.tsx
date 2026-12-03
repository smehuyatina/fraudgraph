import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import cytoscape, { type Core, type ElementDefinition } from 'cytoscape'
import { ArrowLeft, ArrowRight, Crosshair, Focus, Link, Minus, Network, Plus, RotateCw, Search, X } from 'lucide-react'
import { Empty, Heading, Panel, PanelHeader, Problem, Severity } from '../components/ui'
import { useData } from '../hooks/useData'
import { dateTime, human, integer, levels, money, query } from '../services/api'
import { animateTransfers, reducedMotionQuery } from '../services/graphMotion'
import { exportGraphPath } from '../services/graphPathExport'
import type { GraphData, GraphNode, TraceRequest, Transaction } from '../types'
import { findChronologicalPath, findTransferPath, GraphTrace } from './GraphTrace'

const communities = ['#a6a6a6', '#aeaeae', '#9d9d9d', '#a1a1a1', '#adadad', '#a5a5a5']
const graphColors = { LOW: '#878787', MEDIUM: '#a5a5a5', HIGH: '#b2b2b2', CRITICAL: '#9e9e9e' }
const accent = '#ffffff'
const evidenceColor = '#b1b1b1'
const pathColor = '#f0f0f0'
const historyLimit = 80
const nodeKey = (id: string) => 'node:' + id
const edgeKey = (id: string) => 'edge:' + id
const communityColor = (label: string) => communities[Array.from(label).reduce((sum, char) => (31 * sum + char.charCodeAt(0)) % communities.length, 0)]

type GraphView = { focus: string; since: string; until: string; selectionKey: string; trace?: TraceRequest }
type GraphHistory = { entries: GraphView[]; index: number }

function linkedView(id: string, search: string): GraphView {
  const params = new URLSearchParams(search)
  const identifier = (value: string) => /^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$/.test(value) ? value : ''
  const readTime = (key: string) => {
    const value = params.get(key) ?? ''
    if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(?::\d{2}(?:\.\d{1,3})?)?$/.test(value)) return ''
    const date = new Date(value + 'Z')
    return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 16) === value.slice(0, 16) ? value : ''
  }
  const from = readTime('from')
  const to = readTime('to')
  const reversed = !!from && !!to && Date.parse(from + 'Z') > Date.parse(to + 'Z')
  const account = identifier(params.get('account') ?? '')
  const transfer = identifier(params.get('transfer') ?? '')
  const source = identifier(params.get('pathFrom') ?? '')
  const target = identifier(params.get('pathTo') ?? '')
  const order = params.get('pathOrder') ?? 'directed'
  return {
    focus: identifier(params.get('focus') ?? id),
    since: reversed ? '' : from,
    until: reversed ? '' : to,
    selectionKey: transfer ? edgeKey(transfer) : account ? nodeKey(account) : '',
    trace: source && target && source !== target && (order === 'directed' || order === 'chronological')
      ? { source, target, order }
      : undefined,
  }
}

function viewLink({ focus, since, until, selectionKey, trace }: GraphView) {
  const url = new URL(location.href)
  url.search = ''
  url.username = ''
  url.password = ''
  const filters = query({
    focus, from: since, to: until,
    account: selectionKey.startsWith('node:') ? selectionKey.slice(5) : '',
    transfer: selectionKey.startsWith('edge:') ? selectionKey.slice(5) : '',
    pathFrom: trace?.source, pathTo: trace?.target, pathOrder: trace?.order,
  })
  url.hash = filters === '?' ? 'graph' : 'graph' + filters
  return url.href
}

function moveViewport(cy: Core, zoom: number, center: { x: number; y: number }, animate: boolean) {
  const pan = { x: cy.width() / 2 - center.x * zoom, y: cy.height() / 2 - center.y * zoom }
  cy.stop(true)
  if (animate && !window.matchMedia(reducedMotionQuery).matches) {
    cy.animate({ zoom, pan, duration: 260, easing: 'ease-out', queue: false })
  } else {
    cy.viewport({ zoom, pan })
  }
}

function fitGraph(cy: Core, elements = cy.elements(), animate = false) {
  if (elements.empty() || !cy.width() || !cy.height()) return
  const bounds = elements.boundingBox()
  const padding = 84
  const fit = Math.min((cy.width() - padding) / bounds.w, (cy.height() - padding) / bounds.h)
  const zoom = Math.max(cy.minZoom(), Math.min(1.65, fit))
  moveViewport(cy, zoom, { x: (bounds.x1 + bounds.x2) / 2, y: (bounds.y1 + bounds.y2) / 2 }, animate)
}

function transferElements(transfers: Transaction[]): ElementDefinition[] {
  const pairs = new Map<string, Transaction[]>()
  for (const transfer of transfers) {
    const pair = JSON.stringify([transfer.sender, transfer.receiver].sort())
    const edges = pairs.get(pair) ?? []
    edges.push(transfer)
    pairs.set(pair, edges)
  }
  return Array.from(pairs.values()).flatMap(edges => edges.map((edge, index) => {
    const loop = edge.sender === edge.receiver
    const step = Math.min(20, 96 / Math.max(1, edges.length - 1))
    const lane = (index - (edges.length - 1) / 2) * step * (edge.sender <= edge.receiver ? 1 : -1)
    const classes = [loop ? 'loop' : 'connection', index === 0 && !loop ? 'layout-link' : '', edge.alert_ids?.length ? 'flagged' : '']
    return {
      data: { id: edgeKey(edge.id), source: nodeKey(edge.sender), target: nodeKey(edge.receiver), lane,
        loopStep: Math.min(12, 80 / edges.length), label: money(edge.amount_minor, edge.currency) },
      classes: classes.filter(Boolean).join(' '),
    }
  }))
}

function AccountDetails({ account, transfers, onSelect, onFocus }: {
  account: GraphNode; transfers: Transaction[]; onSelect: (key: string) => void; onFocus?: () => void
}) {
  return <>
    <div className="graph-selection"><h4 className="mono">{account.id}</h4><Severity level={account.risk.level} /></div>
    <dl className="facts graph-facts">
      <div><dt>Risk points</dt><dd>{account.risk.points} / 100</dd></div>
      <div><dt>Community</dt><dd>{account.community}</dd></div>
      <div><dt>Incoming transfers</dt><dd>{integer(account.incoming)}</dd></div>
      <div><dt>Outgoing transfers</dt><dd>{integer(account.outgoing)}</dd></div>
      <div><dt>Counterparties</dt><dd>{integer(account.counterparties)}</dd></div>
      <div><dt>Degree</dt><dd>{account.degree.toFixed(3)}</dd></div>
      <div><dt>PageRank</dt><dd>{account.page_rank.toFixed(4)}</dd></div>
    </dl>
    {account.risk.features?.length > 0 && <details className="graph-evidence">
      <summary>Risk contributions</summary>
      <ul>{account.risk.features.map((feature, index) => <li key={index}><b>{human(feature.name)} · {feature.points} pts</b><span>{feature.explanation}</span></li>)}</ul>
    </details>}
    <section className="graph-related" aria-label="Transfers in this view">
      <h5>Transfers in this view <span>{transfers.length}</span></h5>
      {transfers.length ? <ul>{transfers.map(edge => {
        const self = edge.sender === edge.receiver
        const incoming = edge.receiver === account.id
        const other = incoming ? edge.sender : edge.receiver
        return <li key={edge.id}><button type="button" onClick={() => onSelect(edgeKey(edge.id))}>
          <span className="mono">{edge.id}</span><b>{money(edge.amount_minor, edge.currency)}</b>
          <small>{self ? 'Self transfer' : incoming ? 'From ' + other : 'To ' + other}</small>
        </button></li>
      })}</ul> : <p>No transfers for this account in the current view.</p>}
    </section>
    <div className="graph-action actions">
      {onFocus && <button type="button" className="button secondary" onClick={onFocus}><Crosshair size={15} />Focus neighborhood</button>}
      <a className="button secondary" href={'#accounts/' + account.id}>Investigate account</a>
    </div>
  </>
}

function TransferDetails({ transfer, onSelect }: { transfer: Transaction; onSelect: (key: string) => void }) {
  return <>
    <div className="graph-selection"><h4 className="mono">{transfer.id}</h4><Severity level={transfer.risk_level} /></div>
    <p className="graph-amount">{money(transfer.amount_minor, transfer.currency)}</p>
    <time className="graph-time" dateTime={transfer.timestamp}>{dateTime(transfer.timestamp)}</time>
    <div className="graph-route">
      <div><span>Sender</span><button type="button" className="graph-link mono" onClick={() => onSelect(nodeKey(transfer.sender))}>{transfer.sender}</button></div>
      <ArrowRight size={15} aria-hidden="true" />
      <div><span>Receiver</span><button type="button" className="graph-link mono" onClick={() => onSelect(nodeKey(transfer.receiver))}>{transfer.receiver}</button></div>
    </div>
    <dl className="facts graph-facts">
      <div><dt>Type</dt><dd>{human(transfer.type)}</dd></div>
      <div><dt>Status</dt><dd>{human(transfer.status)}</dd></div>
      <div><dt>Currency</dt><dd>{transfer.currency}</dd></div>
      <div><dt>Risk points</dt><dd>{transfer.risk_points} / 100</dd></div>
      {transfer.source_country && <div><dt>Source country</dt><dd>{transfer.source_country}</dd></div>}
      {transfer.destination_country && <div><dt>Destination country</dt><dd>{transfer.destination_country}</dd></div>}
      {transfer.device_id && <div><dt>Device</dt><dd className="mono">{transfer.device_id}</dd></div>}
    </dl>
    {(transfer.alert_ids?.length ?? 0) > 0 && <section className="graph-related"><h5>Linked alerts</h5>
      <div className="chips">{transfer.alert_ids?.map(id => <a key={id} className="chip mono" href={'#alerts/' + id}>Alert {id.slice(0, 8)}</a>)}</div>
    </section>}
    <a className="button secondary graph-action" href={'#transactions/' + transfer.id}>Inspect transaction</a>
  </>
}

export default function Graph({ id, graphQuery, version }: { id: string; graphQuery: string; version: string }) {
  const [entry] = useState(() => linkedView(id, graphQuery))
  const [history, setHistory] = useState<GraphHistory>(() => ({
    entries: [entry], index: 0,
  }))
  const current = history.entries[history.index]
  const { focus, since: appliedSince, until: appliedUntil, selectionKey, trace } = current
  const [draft, setDraft] = useState(focus)
  const [since, setSince] = useState(appliedSince)
  const [until, setUntil] = useState(appliedUntil)
  const [cluster, setCluster] = useState(false)
  const [highlight, setHighlight] = useState(true)
  const [local, setLocal] = useState(0)
  const [follow, setFollow] = useState(false)
  const [share, setShare] = useState<{ url: string; copied: boolean }>()
  const canvas = useRef<HTMLDivElement>(null)
  const core = useRef<Core | undefined>(undefined)
  const fittedInitialPath = useRef(false)
  const graphVersion = follow ? version + ':' + local : version.split(':')[0] + ':' + local
  const iso = (value: string) => value ? new Date(value + 'Z').toISOString() : ''
  const sameScope = focus === entry.focus && appliedSince === entry.since && appliedUntil === entry.until
  const pinnedTransfer = sameScope && entry.selectionKey.startsWith('edge:') ? entry.selectionKey.slice(5) : ''
  const scope = '/graph' + query({
    account: focus, since: iso(appliedSince), until: iso(appliedUntil), limit: 160, transaction: pinnedTransfer,
  })
  const result = useData<GraphData>(scope, graphVersion)
  const data = result.data
  const account = data?.nodes.find(node => nodeKey(node.id) === selectionKey)
  const transfer = data?.edges.find(edge => edgeKey(edge.id) === selectionKey)
  const transfers = account ? data?.edges.filter(edge => edge.sender === account.id || edge.receiver === account.id) ?? [] : []
  const currentLink = viewLink(current)
  const missingSelection = !!selectionKey && !!(data || result.error) && !account && !transfer
  const hasTracePanel = (data?.nodes.length ?? 0) > 1 || !!(trace && (data || result.error))
  const path = useMemo(() => {
    if (!trace) return undefined
    if (!data) return result.error ? null : undefined
    const findPath = trace.order === 'chronological' ? findChronologicalPath : findTransferPath
    return findPath(data.edges, trace.source, trace.target)
  }, [data, result.error, trace])

  const visit = useCallback((update: Partial<GraphView>) => {
    setHistory(history => {
      const current = history.entries[history.index]
      const next = { ...current, ...update }
      const changedScope = next.focus !== current.focus || next.since !== current.since || next.until !== current.until
      if (changedScope) next.trace = undefined
      if (!changedScope && next.selectionKey === current.selectionKey && next.trace?.source === current.trace?.source
          && next.trace?.target === current.trace?.target && next.trace?.order === current.trace?.order) return history
      const entries = [...history.entries.slice(0, history.index + 1), next].slice(-historyLimit)
      return { entries, index: entries.length - 1 }
    })
  }, [])
  const select = useCallback((selectionKey: string) => visit({ selectionKey }), [visit])

  useEffect(() => { setDraft(focus) }, [focus])
  useEffect(() => {
    setSince(appliedSince)
    setUntil(appliedUntil)
  }, [appliedSince, appliedUntil])

  const pulses = useRef<HTMLCanvasElement>(null)

  useEffect(() => {
    const container = canvas.current
    if (!container || !data?.nodes.length) return
    const elements: ElementDefinition[] = [
      ...data.nodes.map(node => ({
        data: { id: nodeKey(node.id), label: node.id, color: graphColors[node.risk.level], community: communityColor(node.community),
          size: Math.min(24, 9 + Math.sqrt(node.counterparties) * 1.15) },
        classes: node.id === focus ? 'anchor' : '',
      })),
      ...transferElements(data.edges),
    ]
    const motion = window.matchMedia(reducedMotionQuery)
    const duration = () => motion.matches ? 0 : 170
    const cy = cytoscape({
      container, elements, minZoom: .18, maxZoom: 4, autounselectify: true,
      style: [
        { selector: 'node, edge', style: { 'transition-duration': duration(), 'transition-timing-function': 'ease-out' } },
        { selector: 'node', style: { 'transition-property': 'opacity, background-color, border-color, overlay-opacity',
          'background-color': 'data(color)', width: 'data(size)', height: 'data(size)',
          label: 'data(label)', color: '#cfcfcf', 'font-family': 'IBM Plex Mono, monospace', 'font-size': 10,
          'text-margin-y': 6, 'text-valign': 'bottom', 'text-outline-color': '#191919', 'text-outline-width': 2,
          'min-zoomed-font-size': 6 } },
        { selector: 'node.community', style: { 'border-width': 1.5, 'border-color': 'data(community)' } },
        { selector: 'edge', style: { 'transition-property': 'opacity, line-color, target-arrow-color, width',
          'curve-style': 'bezier', 'line-color': '#818181', 'target-arrow-color': '#818181',
          'target-arrow-shape': 'triangle', width: 1.25, opacity: .62, 'arrow-scale': .64, 'overlay-padding': 6 } },
        { selector: 'edge.connection', style: { 'curve-style': 'unbundled-bezier', 'control-point-distances': edge => edge.data('lane'), 'control-point-weights': 0.5 } },
        { selector: 'edge.loop', style: { 'control-point-step-size': edge => edge.data('loopStep') } },
        { selector: 'edge.evidence', style: { 'line-color': evidenceColor, 'target-arrow-color': evidenceColor, 'line-style': 'dashed', opacity: .86 } },
        { selector: '.dimmed', style: { opacity: .13, 'text-opacity': 0 } },
        { selector: 'edge.traced', style: { opacity: 1, 'line-style': 'solid', 'line-color': pathColor, 'target-arrow-color': pathColor, width: 2.5, 'z-index': 5 } },
        { selector: 'node.traced', style: { 'border-width': 2, 'border-color': pathColor, 'z-index': 6 } },
        { selector: 'node.anchor, node.active', style: { 'border-width': 2.5, 'border-color': accent } },
        { selector: 'node.active', style: { 'background-color': accent, 'overlay-color': accent, 'overlay-opacity': .18, 'overlay-padding': 8, 'z-index': 8 } },
        { selector: 'edge.active', style: { opacity: 1, 'line-color': accent, 'target-arrow-color': accent, width: 2.5,
          label: 'data(label)', 'font-size': 11, color: '#ededed', 'font-family': 'IBM Plex Mono, monospace',
          'text-outline-width': 3, 'text-outline-color': '#191919', 'z-index': 7 } },
      ],
      layout: { name: 'preset', fit: false },
    })
    const layout = data.nodes.length <= 8
      ? { name: 'circle' as const, radius: Math.max(60, Math.min(cy.width(), cy.height()) * .27) }
      : { name: 'cose' as const, idealEdgeLength: 112, nodeRepulsion: 5200, numIter: 450 }
    cy.elements('node, edge.layout-link').layout({ ...layout, animate: false, fit: false }).run()
    core.current = cy
    fitGraph(cy)
    const stopPulses = pulses.current ? animateTransfers(cy, pulses.current, motion) : undefined
    const updateMotion = () => {
      cy.stop(true, true)
      cy.style().selector('node, edge').style({ 'transition-duration': duration() }).update()
    }
    motion.addEventListener('change', updateMotion)
    cy.on('tapstart', () => cy.stop(true))
    cy.on('tap', 'node, edge', event => select(event.target.id()))
    cy.on('tap', event => { if (event.target === cy) select('') })
    let previousWidth = cy.width()
    let previousHeight = cy.height()
    const resize = new ResizeObserver(() => {
      cy.resize()
      const width = cy.width()
      const height = cy.height()
      cy.panBy({ x: (width - previousWidth) / 2, y: (height - previousHeight) / 2 })
      previousWidth = width
      previousHeight = height
    })
    resize.observe(container)
    return () => {
      stopPulses?.()
      motion.removeEventListener('change', updateMotion)
      resize.disconnect()
      cy.destroy()
      core.current = undefined
    }
  }, [data, focus, select])

  useEffect(() => {
    const cy = core.current
    if (!cy) return
    cy.batch(() => {
      cy.nodes().toggleClass('community', cluster)
      cy.edges('.flagged').toggleClass('evidence', highlight)
      let visible = cy.collection()
      for (const transfer of path ?? []) {
        const edge = cy.getElementById(edgeKey(transfer.id))
        visible = visible.union(edge).union(edge.connectedNodes())
      }
      cy.elements('.traced').difference(visible).removeClass('traced')
      visible.addClass('traced')
      const selected = cy.getElementById(selectionKey)
      cy.elements('.active').difference(selected).removeClass('active')
      if (selected.nonempty()) {
        const adjacent = selectionKey.startsWith('node:') ? selected.closedNeighborhood() : selected.union(selected.connectedNodes())
        visible = visible.union(adjacent)
        selected.addClass('active')
      }
      const dimmed = visible.nonempty() ? cy.elements().difference(visible) : cy.collection()
      cy.elements('.dimmed').difference(dimmed).removeClass('dimmed')
      dimmed.addClass('dimmed')
    })
    if (path?.length && trace === entry.trace && !fittedInitialPath.current) {
      fittedInitialPath.current = true
      fitGraph(cy, cy.elements('.traced'))
    }
  }, [data, focus, selectionKey, cluster, highlight, path, trace, entry.trace])

  function zoom(factor: number) {
    const cy = core.current
    if (!cy) return
    const zoom = cy.zoom()
    const pan = cy.pan()
    const center = { x: (cy.width() / 2 - pan.x) / zoom, y: (cy.height() / 2 - pan.y) / zoom }
    moveViewport(cy, Math.min(cy.maxZoom(), Math.max(cy.minZoom(), zoom * factor)), center, true)
  }
  function applyFocus(value: string, selectionKey = '') {
    const focus = value.trim().toUpperCase()
    setDraft(focus)
    visit({ focus, selectionKey })
  }
  function moveHistory(step: number) {
    setHistory(history => ({
      ...history, index: Math.min(history.entries.length - 1, Math.max(0, history.index + step)),
    }))
  }
  async function copyLink() {
    try {
      await navigator.clipboard.writeText(currentLink)
      setShare({ url: currentLink, copied: true })
    } catch {
      setShare({ url: currentLink, copied: false })
    }
  }
  return <>
    <Heading title="Graph explorer" subtitle="Trace transfers and inspect the records behind each account and connection."
      actions={<><a className="button secondary" href="#graph?dataset=elliptic2">Elliptic2</a><button className="button secondary" onClick={() => setLocal(n => n + 1)}><RotateCw size={15} />Refresh graph</button></>} />
    <Problem error={result.error} />
    <Panel className="graph-panel">
      <PanelHeader title="Transaction graph" detail={data ? data.nodes.length + ' accounts · ' + data.edges.length + ' settled transfers shown' : 'Settled transfers and account relationships'}
        action={<div className="graph-history" role="group" aria-label="Graph history">
          <button type="button" className="icon-button" aria-label="Back in graph history" title="Back" disabled={history.index === 0} onClick={() => moveHistory(-1)}><ArrowLeft size={16} /></button>
          <button type="button" className="icon-button" aria-label="Forward in graph history" title="Forward" disabled={history.index === history.entries.length - 1} onClick={() => moveHistory(1)}><ArrowRight size={16} /></button>
          <button type="button" className="button secondary" onClick={copyLink}><Link size={15} />Copy graph link</button>
        </div>} />
      <div className="graph-filters">
        {share?.url === currentLink && (share.copied
          ? <span className="graph-share-feedback" role="status">Graph link copied.</span>
          : <label className="graph-share-feedback">Copy this link<input className="mono" readOnly value={share.url} onFocus={event => event.currentTarget.select()} /></label>)}
        <form className="toolbar flush" onSubmit={e => { e.preventDefault(); applyFocus(draft) }}>
          <label className="search"><Search size={16} /><input aria-label="Graph account ID" placeholder="Account ID" value={draft} onChange={e => setDraft(e.target.value)} /></label>
          <button className="button secondary"><Crosshair size={15} />Focus account</button>
          {focus && <button className="button secondary" type="button" onClick={() => { setDraft(''); applyFocus('') }}>Clear focus</button>}
        </form>
        <form className="toolbar flush time-filter" onSubmit={e => { e.preventDefault(); visit({ since, until, selectionKey: '' }) }}>
          <label>From UTC<input type="datetime-local" value={since} onChange={e => setSince(e.target.value)} /></label>
          <label>To UTC<input type="datetime-local" value={until} onChange={e => setUntil(e.target.value)} /></label>
          <button className="button secondary">Apply range</button>
          {(appliedSince || appliedUntil) && <button className="button secondary" type="button" onClick={() => { setSince(''); setUntil(''); visit({ since: '', until: '', selectionKey: '' }) }}>Clear range</button>}
        </form>
        {hasTracePanel && <GraphTrace key={scope} accounts={data?.nodes ?? []} path={path} request={trace}
          onTrace={(source, target, order) => visit({ selectionKey: '', trace: { source, target, order } })}
          onFit={() => { if (core.current) fitGraph(core.current, core.current.elements('.traced'), true) }}
          onExport={format => {
            if (data && trace && path?.length) exportGraphPath(format, trace, data, path, {
              focus, since: iso(appliedSince), until: iso(appliedUntil), selectedTransfer: transfer?.id ?? '',
            })
          }}
          onClear={() => visit({ trace: undefined })} onSelect={id => select(edgeKey(id))} />}
      </div>
      <div className="graph-layout" onKeyDown={e => { if (e.key === 'Escape') select('') }}>
        <div className="graph-box">
          <div className="graph-canvas" ref={canvas} aria-label="Directed transaction graph" />
          <canvas className="graph-pulses" ref={pulses} aria-hidden="true" />
          {!data?.nodes.length && <div className="graph-blank"><Network size={26} /><span>{data || result.error ? 'No accounts in this view.' : 'Loading graph…'}</span></div>}
          <div className="graph-controls"><button aria-label="Zoom in" className="icon-button" onClick={() => zoom(1.25)}><Plus size={16} /></button><button aria-label="Zoom out" className="icon-button" onClick={() => zoom(.8)}><Minus size={16} /></button><button aria-label="Fit graph" className="icon-button" onClick={() => { if (core.current) fitGraph(core.current, undefined, true) }}><Focus size={16} /></button></div>
        </div>
        <aside className="graph-inspector" aria-label="Graph element details">
          <div className="graph-inspector-header"><h3>{account ? 'Account' : transfer ? 'Transfer' : 'Selection'}</h3>
            {selectionKey && <button className="icon-button" aria-label="Clear selection" onClick={() => select('')}><X size={15} /></button>}
          </div>
          <div className="graph-inspector-content" key={selectionKey}>
            {account ? <AccountDetails account={account} transfers={transfers} onSelect={select}
              onFocus={account.id !== focus ? () => applyFocus(account.id, nodeKey(account.id)) : undefined} />
              : transfer ? <TransferDetails transfer={transfer} onSelect={select} />
              : missingSelection ? <div className="graph-missing">
                <p>This record is outside the current graph view.</p>
                <a className="button secondary" href={selectionKey.startsWith('edge:') ? '#transactions/' + selectionKey.slice(5) : '#accounts/' + selectionKey.slice(5)}>
                  {selectionKey.startsWith('edge:') ? 'Open transaction details' : 'Open account details'}
                </a>
              </div>
              : <Empty icon={false}>{selectionKey ? 'Loading selected record…' : 'Select an account or transfer.'}</Empty>}
          </div>
          {!!data?.nodes.length && <div className="graph-pickers">
            <label className="graph-select">Account<select aria-label="Select a graph node" value={account?.id ?? ''} onChange={e => select(e.target.value ? nodeKey(e.target.value) : '')}>
              <option value="">Choose an account</option>{data.nodes.map(node => <option key={node.id}>{node.id}</option>)}
            </select></label>
            {data.edges.length > 0 && <label className="graph-select">Transfer<select aria-label="Select a graph transfer" value={transfer?.id ?? ''} onChange={e => select(e.target.value ? edgeKey(e.target.value) : '')}>
              <option value="">Choose a transfer</option>{data.edges.map(edge => <option key={edge.id} value={edge.id}>{edge.id} · {money(edge.amount_minor, edge.currency)}</option>)}
            </select></label>}
          </div>}
          <div className="graph-switches">
            <label><input type="checkbox" checked={highlight} onChange={e => setHighlight(e.target.checked)} />Highlight evidence</label>
            <label><input type="checkbox" checked={cluster} onChange={e => setCluster(e.target.checked)} />Community outlines</label>
            <label><input type="checkbox" checked={follow} onChange={e => setFollow(e.target.checked)} />Follow live changes</label>
          </div>
        </aside>
      </div>
      <div className="chart-legend graph-legend">{levels.map(level => <span key={level}><i className="legend-mark" style={{ background: graphColors[level] }} />{human(level).toLowerCase()}</span>)}<span><i className="legend-mark line" style={{ background: evidenceColor }} />Evidence edge</span></div>
    </Panel>
  </>
}
