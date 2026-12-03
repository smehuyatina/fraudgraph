import { useEffect, useMemo, useRef, useState } from 'react'
import cytoscape, { type Core, type ElementDefinition } from 'cytoscape'
import { animateTransfers, reducedMotionQuery } from '../services/graphMotion'

export type IndexedEdge = { source: string; target: string; transaction_id: string }
type Connection = { source: string; target: string; transactions: string[] }

const nodeID = (cluster: string) => 'cluster:' + cluster
const edgeID = (index: number) => 'pair:' + index

export default function Elliptic2Graph({ cluster, edges, lookupLink }: {
  cluster: string; edges: IndexedEdge[]; lookupLink: (id: string, direction: 'outgoing' | 'incoming') => string
}) {
  const canvas = useRef<HTMLDivElement>(null)
  const pulses = useRef<HTMLCanvasElement>(null)
  const graph = useRef<Core | null>(null)
  const [selected, setSelected] = useState(nodeID(cluster))

  const { clusters, connections } = useMemo(() => {
    const clusters = new Set([cluster])
    const pairs = new Map<string, Connection>()
    for (const { source, target, transaction_id } of edges) {
      clusters.add(source).add(target)
      const key = source + ':' + target
      let pair = pairs.get(key)
      if (!pair) {
        pair = { source, target, transactions: [] }
        pairs.set(key, pair)
      }
      pair.transactions.push(transaction_id)
    }
    return { clusters: [...clusters], connections: [...pairs.values()] }
  }, [cluster, edges])

  useEffect(() => {
    if (!canvas.current || !pulses.current) return
    const peers = clusters.length - 1
    const radius = Math.max(110, peers * 14)
    const nodes: ElementDefinition[] = clusters.map((id, index) => {
      const angle = (index - 1) * 2 * Math.PI / Math.max(1, peers) - Math.PI / 2
      return {
        data: { id: nodeID(id), label: id },
        position: index === 0 ? { x: 0, y: 0 } : { x: radius * Math.cos(angle), y: radius * Math.sin(angle) },
        classes: index === 0 ? 'root' : '',
      }
    })
    const cy = cytoscape({
      container: canvas.current,
      elements: [...nodes, ...connections.map(({ source, target, transactions }, index) => ({
        data: { id: edgeID(index), source: nodeID(source), target: nodeID(target), label: String(transactions.length) },
      }))],
      layout: { name: 'preset', fit: false },
      minZoom: .15, maxZoom: 3, autounselectify: true, autoungrabify: true,
      style: [
        { selector: 'node', style: { label: 'data(label)', color: '#dedede', 'background-color': '#999', width: 14, height: 14,
          'font-size': 11, 'font-family': 'IBM Plex Mono, monospace', 'text-valign': 'bottom', 'text-margin-y': 5,
          'text-outline-color': '#191919', 'text-outline-width': 2, 'min-zoomed-font-size': 7 } },
        { selector: 'node.root', style: { 'background-color': '#fff', width: 24, height: 24, 'border-color': '#777', 'border-width': 3 } },
        { selector: 'node.active', style: { 'border-color': '#fff', 'border-width': 3 } },
        { selector: 'edge', style: { 'curve-style': 'bezier', 'line-color': '#888', width: 1.5, 'target-arrow-shape': 'triangle', 'target-arrow-color': '#aaa' } },
        { selector: 'edge.active', style: { width: 3, 'line-color': '#fff', 'target-arrow-color': '#fff',
          label: 'data(label)', color: '#fff', 'font-size': 12, 'text-outline-color': '#191919', 'text-outline-width': 2 } },
        { selector: '.dimmed', style: { opacity: .22 } },
      ],
    })
    graph.current = cy
    const fit = () => {
      cy.resize()
      cy.fit(cy.elements(), 34)
      if (cy.zoom() > 1.35) {
        cy.zoom(1.35)
        cy.center()
      }
    }
    fit()
    const resize = new ResizeObserver(fit)
    resize.observe(canvas.current)
    cy.on('tap', 'node, edge', event => setSelected(event.target.id()))
    const stop = animateTransfers(cy, pulses.current, matchMedia(reducedMotionQuery))
    return () => {
      resize.disconnect()
      stop()
      cy.destroy()
      graph.current = null
    }
  }, [clusters, connections])

  useEffect(() => {
    const cy = graph.current
    if (!cy) return
    const active = cy.getElementById(selected)
    cy.batch(() => {
      cy.elements().removeClass('active dimmed')
      if (active.empty()) return
      active.addClass('active')
      if (selected === nodeID(cluster)) return
      const related = selected.startsWith('cluster:') ? active.closedNeighborhood() : active.union(active.connectedNodes())
      cy.elements().difference(related).addClass('dimmed')
    })
  }, [clusters, connections, selected, cluster])

  const pair = selected.startsWith('pair:') ? connections[Number(selected.slice(5))] : undefined
  const selectedCluster = selected.startsWith('cluster:') ? selected.slice(8) : cluster
  const relatedCount = edges.filter(edge => edge.source === selectedCluster || edge.target === selectedCluster).length

  return <div className="elliptic2-visual">
    <div className="elliptic2-viewport">
      <div className="graph-canvas" ref={canvas} aria-label="Directed Elliptic2 cluster graph" />
      <canvas className="graph-pulses" ref={pulses} aria-hidden="true" />
      <button className="button secondary elliptic2-fit" onClick={() => graph.current?.fit(undefined, 42)}>Fit graph</button>
    </div>
    <aside className="elliptic2-inspector" aria-label="Elliptic2 graph details">
      <p>{clusters.length} clusters · {connections.length} directed connections · {edges.length} transfers on this page</p>
      <label className="graph-select">Inspect graph element
        <select value={selected} onChange={event => setSelected(event.target.value)}>
          <optgroup label="Clusters">{clusters.map(id => <option key={id} value={nodeID(id)}>Cluster {id}</option>)}</optgroup>
          <optgroup label="Connections">{connections.map(({source, target, transactions}, index) =>
            <option key={edgeID(index)} value={edgeID(index)}>{source} → {target} ({transactions.length})</option>)}</optgroup>
        </select>
      </label>
      {pair ? <div>
        <h3 className="mono">{pair.source} → {pair.target}</h3>
        <p>Transaction IDs on this page</p>
        <ul className="mono elliptic2-transaction-ids">{pair.transactions.map((id, index) => <li key={index}>{id}</li>)}</ul>
      </div> : <div>
        <h3>Cluster <span className="mono">{selectedCluster}</span></h3>
        <p>{relatedCount} related transfers on this page</p>
        <div className="actions">
          <a className="button secondary" href={lookupLink(selectedCluster, 'incoming')}>Incoming</a>
          <a className="button secondary" href={lookupLink(selectedCluster, 'outgoing')}>Outgoing</a>
        </div>
      </div>}
    </aside>
  </div>
}
