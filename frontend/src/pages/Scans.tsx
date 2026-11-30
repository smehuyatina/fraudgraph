import { useEffect, useRef, useState } from 'react'
import cytoscape from 'cytoscape'
import { Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { api, integer, post, socketProtocols } from '../services/api'
import { downloadText } from '../services/download'

type TransactionNode = { id: string; time_step: number; source_label: string; in_degree: number; out_degree: number }
type EllipticGraph = {
  nodes: number; edges: number; weak_components: number; neighborhood_root: string; neighborhood_truncated: boolean
  source_labels: Record<string, number>; time_steps: Record<string, number>; neighborhood: TransactionNode[]
  neighborhood_edges: { from: string; to: string }[]
}
type ResearchGroup = { id: string; source_label: string; nodes: string[]; edges: { from: string; to: string }[]; truncated: boolean }
type Research = { edge_source: string; options: { seed: number; sample: number; component?: string }; components: ResearchGroup[] }
type Finding = { id: string; type: string; accounts: string[]; transactions: string[]; risk_contribution: number; explanation: string; evidence: Record<string, unknown> }
type Banking = { accounts: number; transactions: number; deduplicated_transactions: number; findings: Finding[]; risk_bands: Record<string, number> }
type ModelQuality = {
  inference_allowed: boolean; reasons: string[]; specificity: number; holdout_positive: number; holdout_negative: number
  baseline?: { version: string; roc_auc: number; pr_auc: number; f1: number; recall: number; specificity: number }
}
type Model = {
  id: string; version: string; training_sha256: string; threshold: number; quality?: ModelQuality; training_labels: number; calibration_labels: number
  features: string[]; limitations: string[]
  holdout: { precision: number; recall: number; f1: number; roc_auc: number; pr_auc: number;
    confusion: { tp: number; fp: number; tn: number; fn: number }; precision_recall: { precision: number; recall: number }[] }
}
type Inference = {
  model_id: string; version: string; threshold: number; transactions: number; components?: number; indicators: number
  sample_predictions: { transaction_id?: string; component_id?: string; model_score: number; indicator: boolean }[]
}
type Scan = {
  profile: string; model?: Model; inference?: Inference; graph?: EllipticGraph; research?: Research; banking?: Banking
  id: string; dataset_name: string; dataset_sha256: string; status: string; stage: string
  created: string; started?: string; finished?: string; records: number; records_per_second: number
  files?: { name: string; records: number }[]; error?: string
}

export default function Scans({ id, auth, reports }: { id: string; auth: number; reports: boolean }) {
  const [items, setItems] = useState<Scan[]>([])
  const [scan, setScan] = useState<Scan>()
  const [issue, setIssue] = useState('')
  const [busy, setBusy] = useState(false)
  const selected = scan?.id === id ? scan : undefined
  const visible = reports ? items.filter(item => item.status === 'completed') : items

  useEffect(() => {
    const request = new AbortController()
    let timer: ReturnType<typeof setTimeout>
    let socket: WebSocket | undefined
    async function update() {
      try {
        if (!id) {
          const list = await api<{ items: Scan[] }>('/scans?limit=128', { signal: request.signal })
          setItems(list.items)
        } else {
          const result = await api<Scan>('/scans/' + id, { signal: request.signal })
          setScan(result)
          if (!request.signal.aborted && ['running', 'queued'].includes(result.status)) {
            const protocol = location.protocol === 'https:' ? 'wss:' : 'ws:'
            socket = new WebSocket(protocol + '//' + location.host + '/api/v1/scans/' + id + '/stream', socketProtocols())
            let terminal = false
            socket.onmessage = event => {
              const update = JSON.parse(event.data) as Scan
              terminal = !['running', 'queued'].includes(update.status)
              setScan(update)
            }
            socket.onclose = () => {
              if (!request.signal.aborted && !terminal) timer = setTimeout(update, 1500)
            }
          }
        }
      } catch (error) {
        if (!request.signal.aborted) setIssue((error as Error).message)
      }
    }
    setIssue('')
    update()
    return () => {
      request.abort()
      socket?.close()
      clearTimeout(timer)
    }
  }, [id, auth])

  async function cancel() {
    setBusy(true)
    setIssue('')
    try { setScan(await post<Scan>('/scans/' + id + '/cancel')) }
    catch (error) { setIssue((error as Error).message) }
    finally { setBusy(false) }
  }

  async function download(format: 'json' | 'csv') {
    try {
      const body = format === 'csv' ? await api<string>('/scans/' + id + '/findings?format=csv', undefined, 'text') :
        JSON.stringify(await api<unknown>('/scans/' + id + '/report'), null, 2)
      downloadText('fraudgraph-' + id + '.' + format, body, format)
    } catch (error) { setIssue((error as Error).message) }
  }

  return <>
    <h1>{id ? (selected?.profile === 'elliptic1' ? 'Elliptic1 Graph Scan' :
      selected?.profile === 'elliptic2_research' ? 'Elliptic2 Research Mode' :
      selected?.profile === 'banking' ? 'Banking Scan' : selected?.profile === 'elliptic1_train' ? 'Elliptic1 Model Training' :
      selected?.profile === 'elliptic1_infer' ? 'Elliptic1 Model Inference' : selected?.profile === 'elliptic2_train' ? 'Elliptic2 Model Training' :
      selected?.profile === 'elliptic2_infer' ? 'Elliptic2 Model Inference' : 'Quick Scan') : reports ? 'Investigation Reports' : 'Scan History'}</h1>
    {issue && <p role="alert">{issue}</p>}
    <section className="panel dataset-panel">
      {!id ? (visible.length === 0 ? <p>No scans yet. <a href="#dataset-library">Open Dataset Library</a></p> :
        <div className="table-wrap"><table><thead><tr><th>Dataset</th><th>Status</th><th>Records</th></tr></thead>
        <tbody>{visible.map(item => <tr key={item.id}><td><a href={'#' + (reports ? 'investigation-reports/' : 'scan-history/') + item.id}>{item.dataset_name}</a></td>
          <td>{item.status}</td><td className="mono">{integer(item.records)}</td></tr>)}</tbody></table></div>
      ) : selected ? <>
        <h2>{selected.dataset_name}</h2>
        <p className="muted">{selected.profile === 'elliptic1' ? 'Reconstructs a directed graph of transactions and preserves source labels.' : selected.profile === 'elliptic2_research' ? 'Samples labeled components and reconstructs edges from the supplied files.' : selected.profile === 'banking' ? 'Applies account-level transaction rules and heuristic risk scoring.' : selected.profile === 'elliptic1_train' ? 'Trains on earlier labeled timesteps and evaluates on later labeled timesteps.' :
        selected.profile === 'elliptic1_infer' ? 'Applies one selected model to transaction graph features.' : selected.profile === 'elliptic2_train' ? 'Trains and evaluates a structural baseline with a cluster-disjoint split.' :
        selected.profile === 'elliptic2_infer' ? 'Scores complete selected subgraphs with the chosen compatible model.' : 'Checks CSV structure and counts records.'}</p>
        <p role="status">{selected.status} · {selected.stage.replaceAll('_', ' ')} · {integer(selected.records)} records · {integer(selected.records_per_second)} records/s</p>
        {selected.started && <p>Elapsed {integer(Math.max(0, Math.round(((selected.finished ? Date.parse(selected.finished) : Date.now()) - Date.parse(selected.started)) / 1000)))} s</p>}
        {selected.error && <p role="alert">{selected.error}</p>}
        {['queued', 'running'].includes(selected.status) && <button className="button" disabled={busy} onClick={cancel}>Cancel scan</button>}
        {selected.status === 'completed' && <>
          {selected.graph && <EllipticResult graph={selected.graph} />}
          {selected.research && <ResearchResult research={selected.research} />}
          {selected.banking && <BankingResult result={selected.banking} />}
          {selected.model && <ModelResult model={selected.model} />}
          {selected.inference && <InferenceResult result={selected.inference} />}
          <dl className="dataset-provenance"><dt>Scan ID</dt><dd>{selected.id}</dd><dt>Dataset checksum</dt><dd>{selected.dataset_sha256}</dd>
            <dt>Completed at</dt><dd>{selected.finished}</dd></dl>
          <div className="table-wrap"><table><thead><tr><th>CSV file</th><th>Records</th></tr></thead>
            <tbody>{selected.files?.map(file => <tr key={file.name}><td>{file.name}</td><td className="mono">{integer(file.records)}</td></tr>)}</tbody></table></div>
          <div className="actions scan-export">
            <button className="button" onClick={() => download('json')}>Export JSON</button>
            {selected.banking && <button className="button" onClick={() => download('csv')}>Export findings CSV</button>}
            <button className="button" onClick={() => window.print()}>Print / Save as PDF</button>
          </div>
        </>}
      </> : <p>Loading scan…</p>}
    </section>
    {!!id && <a href={reports ? "#investigation-reports" : "#scan-history"}>{reports ? "Back to reports" : "Back to Scan History"}</a>}
  </>
}

function EllipticResult({ graph }: { graph: EllipticGraph }) {
  const canvas = useRef<HTMLDivElement>(null)
  const [selected, setSelected] = useState<TransactionNode>()
  useEffect(() => {
    if (!canvas.current || !graph.neighborhood.length) return
    const instance = cytoscape({
      container: canvas.current,
      elements: [
        ...graph.neighborhood.map(node => ({ data: { id: 'tx:' + node.id, label: node.id, info: node } })),
        ...graph.neighborhood_edges.map((edge, i) => ({ data: { id: 'edge:' + i, source: 'tx:' + edge.from, target: 'tx:' + edge.to } })),
      ],
      layout: { name: 'breadthfirst', directed: true, roots: ['tx:' + graph.neighborhood_root], padding: 24 },
      style: [
        { selector: 'node', style: { label: 'data(label)', 'font-size': 10, 'background-color': '#517eab', 'text-valign': 'bottom' } },
        { selector: 'edge', style: { 'curve-style': 'bezier', 'target-arrow-shape': 'triangle', 'target-arrow-color': '#596d80', 'line-color': '#596d80', width: 1 } },
        { selector: 'node:selected', style: { 'border-width': 3, 'border-color': '#1c3c5b' } },
      ],
    })
    instance.on('tap', 'node', event => setSelected(event.target.data('info')))
    return () => { instance.destroy() }
  }, [graph])
  return <>
    <h3>Directed transaction graph</h3>
    <p>{integer(graph.nodes)} transactions · {integer(graph.edges)} directed edges · {integer(graph.weak_components)} weak components · {Object.keys(graph.time_steps).length} time steps</p>
    <p>Source labels · {Object.entries(graph.source_labels).map(([name, count]) => name + ' ' + integer(count)).join(' · ')}</p>
    <p className="scan-private">Neighborhood of transaction <span className="mono">{graph.neighborhood_root}</span>{graph.neighborhood_truncated && ' · Limited view'}</p>
    <div className="graph-canvas scan-private" ref={canvas} aria-label="Elliptic1 transaction neighborhood" />
    {selected && <p className="scan-private">Transaction <span className="mono">{selected.id}</span> · timestep {selected.time_step} · source label {selected.source_label} · {selected.in_degree} incoming · {selected.out_degree} outgoing</p>}
  </>
}

function ResearchResult({ research }: { research: Research }) {
  const [id, setID] = useState(research.components[0]?.id)
  const [node, setNode] = useState('')
  const canvas = useRef<HTMLDivElement>(null)
  const group = research.components.find(item => item.id === id)
  useEffect(() => {
    if (!canvas.current || !group) return
    const cy = cytoscape({
      container: canvas.current,
      elements: [
        ...group.nodes.map(node => ({ data: { id: 'cluster:' + node, label: node } })),
        ...group.edges.map((edge, i) => ({ data: { id: 'edge:' + i, source: 'cluster:' + edge.from, target: 'cluster:' + edge.to } })),
      ],
      layout: { name: 'circle', padding: 24 },
      style: [
        { selector: 'node', style: { 'background-color': '#517eab', label: 'data(label)', 'font-size': 10 } },
        { selector: 'edge', style: { 'curve-style': 'bezier', 'target-arrow-shape': 'triangle', 'target-arrow-color': '#596d80', 'line-color': '#596d80', width: 1 } },
      ],
    })
    cy.on('tap', 'node', event => setNode(event.target.data('label')))
    return () => { cy.destroy() }
  }, [group])
  return <>
    <h3>Sampled cluster subgraphs</h3>
    <p>{research.components.length} components · seed {research.options.seed} · edges from {research.edge_source}</p>
    <label className="scan-private">Component <select value={id} onChange={event => { setID(event.target.value); setNode('') }}>
      {research.components.map(item => <option key={item.id} value={item.id}>{item.id} · {item.source_label}</option>)}
    </select></label>
    {group && <p>Source label {group.source_label} · {group.nodes.length} clusters · {group.edges.length} unique directed edges{group.truncated && ' · Limited view'}</p>}
    <div className="graph-canvas scan-private" ref={canvas} aria-label="Elliptic2 cluster subgraph" />
    {group && <div className="dataset-controls scan-private">
      <label>Cluster in subgraph<select value={node} onChange={event => setNode(event.target.value)}>
        <option value="">Select a cluster</option>
        {group.nodes.map(cluster => <option key={cluster} value={cluster}>{cluster}</option>)}
      </select></label>
      {node && <a className="button" href={'#blockchain-intelligence/' + node}>Look up indexed edges</a>}
    </div>}
  </>
}

function BankingResult({ result }: { result: Banking }) {
  return <>
    <h3>Executive summary</h3>
    <p>{integer(result.transactions)} transactions · {integer(result.accounts)} accounts · {integer(result.deduplicated_transactions)} repeat records skipped</p>
    <p>{Object.entries(result.risk_bands).map(([name, count]) => name + ' ' + integer(count)).join(' · ')}</p>
    <h3>Deterministic findings</h3>
    <p className="muted">Findings indicate risk. Risk points are heuristic.</p>
    {!result.findings.length ? <p>No indicators in the configured rule windows.</p> : result.findings.map(finding =>
      <details key={finding.id} open>
        <summary>{finding.type.replaceAll('_', ' ')} · {finding.risk_contribution} points · <span className="mono">{finding.id}</span></summary>
        <p>{finding.explanation}</p>
        <p>Accounts {finding.accounts.join(', ')} · Transactions {finding.transactions.join(', ')}</p>
        <ul>{Object.entries(finding.evidence).map(([key, value]) => <li key={key}>{key} · {JSON.stringify(value)}</li>)}</ul>
      </details>)}
  </>
}

const percent = (n: number) => new Intl.NumberFormat('en', { style: 'percent', maximumFractionDigits: 2 }).format(n)

function ModelResult({ model }: { model: Model }) {
  const m = model.holdout
  const oneClass = (m.confusion.tp + m.confusion.fp === 0) || (m.confusion.tn + m.confusion.fn === 0)
  return <>
    <h3>Held-out model evaluation</h3>
    {(oneClass || m.roc_auc <= 0.5) && <p role="status">
      {oneClass ? 'The selected threshold assigned the same class to every held-out example. ' : ''}
      {m.roc_auc <= 0.5 ? 'ROC-AUC was at or below 0.5 on this held-out sample.' : ''}
    </p>}
    <p>{model.version} · {integer(model.training_labels)} training labels · {integer(model.calibration_labels)} calibration labels</p>
    <p>Features {model.features.join(' · ')} · threshold {percent(model.threshold)}</p>
    <div className="table-wrap"><table><thead><tr><th>Precision</th><th>Recall</th><th>F1</th><th>PR-AUC</th><th>ROC-AUC</th></tr></thead>
      <tbody><tr>{[m.precision, m.recall, m.f1, m.pr_auc, m.roc_auc].map((n, i) => <td className="mono" key={i}>{percent(n)}</td>)}</tr></tbody></table></div>
    {model.quality && <section>
      <h4>Inference eligibility</h4>
      <p>{model.quality.inference_allowed ? 'Approved for Elliptic2 research inference.' : 'Blocked from Elliptic2 inference.'}</p>
      {model.quality.reasons.length > 0 && <ul>{model.quality.reasons.map(reason => <li key={reason}>{reason}</li>)}</ul>}
      {model.quality.baseline && <div className="table-wrap"><table>
        <caption>Same holdout · {model.quality.holdout_positive} positive and {model.quality.holdout_negative} negative</caption>
        <thead><tr><th>Features</th><th>ROC-AUC</th><th>PR-AUC</th><th>Recall</th><th>Specificity</th></tr></thead>
        <tbody><tr><th>Two-feature baseline</th>
          {[model.quality.baseline.roc_auc, model.quality.baseline.pr_auc, model.quality.baseline.recall, model.quality.baseline.specificity].map((n, i) => <td className="mono" key={i}>{percent(n)}</td>)}</tr>
        <tr><th>Expanded structural model</th>
          {[m.roc_auc, m.pr_auc, m.recall, model.quality.specificity].map((n, i) => <td className="mono" key={i}>{percent(n)}</td>)}</tr></tbody>
      </table></div>}
    </section>}
    <div className="table-wrap"><table><caption>Confusion matrix</caption><thead><tr><th></th><th>Predicted illicit</th><th>Predicted licit</th></tr></thead>
      <tbody><tr><th>Source illicit</th><td>{m.confusion.tp}</td><td>{m.confusion.fn}</td></tr>
      <tr><th>Source licit</th><td>{m.confusion.fp}</td><td>{m.confusion.tn}</td></tr></tbody></table></div>
    <div aria-label="Precision-recall curve"><ResponsiveContainer width="100%" height={240}>
      <LineChart data={m.precision_recall} margin={{ top: 12, right: 20, bottom: 20, left: 6 }}>
        <XAxis type="number" dataKey="recall" domain={[0, 1]} label={{ value: 'Recall', position: 'insideBottom', offset: -12 }} />
        <YAxis type="number" domain={[0, 1]} label={{ value: 'Precision', angle: -90, position: 'insideLeft' }} />
        <Tooltip /><Line type="linear" dataKey="precision" dot={false} stroke="#254e73" isAnimationActive={false} />
      </LineChart>
    </ResponsiveContainer></div>
    <ul>{model.limitations.map(item => <li key={item}>{item}</li>)}</ul>
  </>
}
function InferenceResult({ result }: { result: Inference }) {
  return <>
    <h3>Model predictions</h3>
    <p>{result.version} · threshold {percent(result.threshold)} · {integer(result.indicators)} of {integer(result.components ?? result.transactions)} {result.components ? 'components' : 'transactions'} flagged</p>
    <p className="muted">Scores are model indicators. Graph results display the separate source labels.</p>
    <div className="table-wrap scan-private"><table><thead><tr><th>{result.components ? 'Sample component' : 'Sample transaction'}</th><th>Model score</th><th>Indicator</th></tr></thead>
      <tbody>{result.sample_predictions.map(item => <tr key={item.component_id ?? item.transaction_id}><td className="mono">{item.component_id ?? item.transaction_id}</td>
        <td className="mono">{percent(item.model_score)}</td><td>{item.indicator ? 'Flagged' : 'Below threshold'}</td></tr>)}</tbody></table></div>
  </>
}
