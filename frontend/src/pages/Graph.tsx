import { useEffect, useRef, useState } from 'react'
import cytoscape, { type Core, type ElementDefinition } from 'cytoscape'
import { Crosshair, Focus, Minus, Network, Plus, RotateCw, Search } from 'lucide-react'
import { Empty, Heading, Panel, PanelHeader, Problem, Severity } from '../components/ui'
import { useData } from '../hooks/useData'
import { colors, dateTime, human, levels, money, query } from '../services/api'
import type { GraphData, GraphNode, Transaction } from '../types'

type Selection = { type: 'account'; value: GraphNode } | { type: 'transaction'; value: Transaction }
const communities = ['#6c6387', '#48776f', '#517eab', '#93617e', '#6c7948', '#9a6948']
const evidenceColor = '#99613c'
const communityColor = (label: string) => communities[Array.from(label).reduce((sum, char) => (31 * sum + char.charCodeAt(0)) % communities.length, 0)]
const amountSize = (minor: number) => Math.min(5, .8 + Math.log10(Math.max(1, minor)) / 1.6)

export default function Graph({ id, version }: { id: string; version: string }) {
  const [focus, setFocus] = useState(id)
  const [draft, setDraft] = useState(id)
  const [since, setSince] = useState('')
  const [until, setUntil] = useState('')
  const [display, setDisplay] = useState({ since: '', until: '' })
  const [cluster, setCluster] = useState(false)
  const [highlight, setHighlight] = useState(true)
  const [local, setLocal] = useState(0)
  const [follow, setFollow] = useState(false)
  const [selection, setSelection] = useState<Selection>()
  const canvas = useRef<HTMLDivElement>(null)
  const core = useRef<Core | undefined>(undefined)
  const graphVersion = follow ? version + ':' + local : version.split(':')[0] + ':' + local
  const iso = (value: string) => value ? new Date(value + 'Z').toISOString() : ''
  const result = useData<GraphData>('/graph' + query({ account: focus, since: iso(display.since), until: iso(display.until), limit: 160 }), graphVersion)
  const data = result.data
  useEffect(() => {
    if (!canvas.current || !data?.nodes.length) return
    const elements: ElementDefinition[] = [
      ...data.nodes.map(node => ({
        data: { id: 'node:' + node.id, label: node.id, info: node, color: colors[node.risk.level], border: cluster ? communityColor(node.community) : '#3a5367', size: Math.min(38, 16 + node.counterparties / 2) },
        classes: node.id === focus ? 'anchor' : '',
      })),
      ...data.edges.map(edge => ({
        data: { id: 'edge:' + edge.id, source: 'node:' + edge.sender, target: 'node:' + edge.receiver, label: money(edge.amount_minor, edge.currency), info: edge, width: amountSize(edge.amount_minor) },
        classes: highlight && edge.alert_ids?.length ? 'flagged' : '',
      })),
    ]
    const cy = cytoscape({
      container: canvas.current, elements, minZoom: .2, maxZoom: 4, wheelSensitivity: .5,
      style: [
        { selector: 'node', style: { 'background-color': 'data(color)', 'border-color': 'data(border)', 'border-width': cluster ? 4 : 2, width: 'data(size)', height: 'data(size)', label: 'data(label)', color: '#172a3c', 'font-family': 'IBM Plex Mono, monospace', 'font-size': 10, 'text-margin-y': 5, 'text-valign': 'bottom', 'text-outline-color': '#f5f7f9', 'text-outline-width': 2 } },
        { selector: 'node.anchor, node:selected', style: { 'border-width': 4, 'border-color': '#1c3c5b', 'font-size': 12 } },
        { selector: 'edge', style: { 'curve-style': 'bezier', 'line-color': '#8293a3', 'target-arrow-color': '#62788b', 'target-arrow-shape': 'triangle', width: 'data(width)', opacity: .6, 'arrow-scale': .82 } },
        { selector: 'edge.flagged', style: { 'line-color': evidenceColor, 'target-arrow-color': evidenceColor, opacity: .85 } },
        { selector: 'edge:selected', style: { opacity: 1, 'line-color': '#254e73', 'target-arrow-color': '#254e73', label: 'data(label)', 'font-size': 11, color: '#172a3c', 'font-family': 'IBM Plex Mono, monospace', 'text-outline-width': 2, 'text-outline-color': '#f5f7f9' } },
      ],
      layout: { name: 'cose', animate: false, padding: 44, idealEdgeLength: 76, nodeRepulsion: 6500, numIter: 450 },
    })
    core.current = cy
    cy.on('tap', 'node', e => setSelection({ type: 'account', value: e.target.data('info') }))
    cy.on('tap', 'edge', e => setSelection({ type: 'transaction', value: e.target.data('info') }))
    cy.on('tap', e => { if (e.target === cy) setSelection(undefined) })
    const resize = new ResizeObserver(() => cy.resize())
    resize.observe(canvas.current)
    return () => { resize.disconnect(); cy.destroy(); core.current = undefined }
  }, [data, cluster, highlight, focus])

  function zoom(factor: number) {
    const cy = core.current
    if (cy) cy.zoom({ level: cy.zoom() * factor, renderedPosition: { x: cy.width() / 2, y: cy.height() / 2 } })
  }
  function applyFocus(value: string) {
    setFocus(value.trim().toUpperCase())
    setSelection(undefined)
  }
  const selected = selection?.value
  return <>
    <Heading title="Graph explorer" subtitle="Trace directed transfers, inspect account communities and review transaction evidence."
      actions={<button className="button secondary" onClick={() => setLocal(n => n + 1)}><RotateCw size={15} />Refresh graph</button>} />
    <Problem error={result.error} />
    <Panel>
      <PanelHeader title="Transaction graph" detail={data ? data.nodes.length + ' accounts · ' + data.edges.length + ' settled transfers shown' : 'Settled transfers and account relationships'} />
      <div className="graph-filters">
        <form className="toolbar flush" onSubmit={e => { e.preventDefault(); applyFocus(draft) }}>
          <label className="search"><Search size={16} /><input aria-label="Graph account ID" placeholder="Account ID" value={draft} onChange={e => setDraft(e.target.value)} /></label>
          <button className="button secondary"><Crosshair size={15} />Focus account</button>
          {focus && <button className="button secondary" type="button" onClick={() => { setDraft(''); applyFocus('') }}>Clear focus</button>}
        </form>
        <form className="toolbar flush time-filter" onSubmit={e => { e.preventDefault(); setDisplay({ since, until }); setSelection(undefined) }}>
          <label>From UTC<input type="datetime-local" value={since} onChange={e => setSince(e.target.value)} /></label>
          <label>To UTC<input type="datetime-local" value={until} onChange={e => setUntil(e.target.value)} /></label>
          <button className="button secondary">Apply range</button>
          {(display.since || display.until) && <button className="button secondary" type="button" onClick={() => { setSince(''); setUntil(''); setDisplay({ since: '', until: '' }) }}>Clear range</button>}
        </form>
      </div>
      <div className="graph-layout">
        <div className="graph-box">
          <div className="graph-canvas" ref={canvas} aria-label="Directed transaction graph" />
          {!data?.nodes.length && <div className="graph-blank"><Network size={26} /><span>No accounts in this view.</span></div>}
          <div className="graph-controls"><button aria-label="Zoom in" className="icon-button" onClick={() => zoom(1.25)}><Plus size={16} /></button><button aria-label="Zoom out" className="icon-button" onClick={() => zoom(.8)}><Minus size={16} /></button><button aria-label="Fit graph" className="icon-button" onClick={() => core.current?.fit(undefined, 35)}><Focus size={16} /></button></div>
        </div>
        <aside className="graph-inspector">
          <h3>Selection</h3>
          {selection?.type === 'account' ? <div>
            <div className="graph-selection"><b className="mono">{selection.value.id}</b><Severity level={selection.value.risk.level} /></div>
            <dl className="facts"><div><dt>Risk</dt><dd>{selection.value.risk.points} / 100</dd></div><div><dt>Counterparties</dt><dd>{selection.value.counterparties}</dd></div><div><dt>Degree</dt><dd>{selection.value.degree.toFixed(3)}</dd></div><div><dt>PageRank</dt><dd>{selection.value.page_rank.toFixed(4)}</dd></div></dl>
            <p className="muted graph-community">Community · {selection.value.community}</p>
            <a className="button primary" href={'#accounts/' + selection.value.id}>Investigate account</a>
          </div> : selection?.type === 'transaction' ? <div>
            <div className="graph-selection"><b className="mono">{money(selection.value.amount_minor, selection.value.currency)}</b><Severity level={selection.value.risk_level} /></div>
            <time dateTime={selection.value.timestamp}>{dateTime(selection.value.timestamp)}</time>
            <dl className="facts"><div><dt>Sender</dt><dd>{selection.value.sender}</dd></div><div><dt>Receiver</dt><dd>{selection.value.receiver}</dd></div></dl>
            <div className="chips">{selection.value.alert_ids?.map(a => <a key={a} className="chip mono" href={'#alerts/' + a}>Alert {a.slice(0, 8)}</a>)}</div>
            <a className="button primary" href={'#transactions/' + selection.value.id}>Inspect transaction</a>
          </div> : <Empty icon={false}>Select an account or transfer.</Empty>}
          <div className="graph-switches">
            <label><input type="checkbox" checked={highlight} onChange={e => setHighlight(e.target.checked)} />Highlight evidence</label>
            <label><input type="checkbox" checked={cluster} onChange={e => setCluster(e.target.checked)} />Community outlines</label>
            <label><input type="checkbox" checked={follow} onChange={e => setFollow(e.target.checked)} />Follow live changes</label>
          </div>
          {!selected && data?.nodes.length ? <label className="graph-select">Select account<select aria-label="Select a graph node" value="" onChange={e => {
            const value = data.nodes.find(a => a.id === e.target.value)
            if (value) { core.current?.getElementById('node:' + value.id).select(); setSelection({ type: 'account', value }) }
          }}><option value="">Choose an account</option>{data.nodes.map(node => <option key={node.id}>{node.id}</option>)}</select></label> : null}
        </aside>
      </div>
      <div className="chart-legend graph-legend">{levels.map(level => <span key={level}><i className="legend-mark" style={{ background: colors[level] }} />{human(level).toLowerCase()}</span>)}<span><i className="legend-mark line" style={{ background: evidenceColor }} />Evidence edge</span></div>
    </Panel>
  </>
}
