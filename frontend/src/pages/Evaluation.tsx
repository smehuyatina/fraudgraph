import { Empty, Heading, Panel, PanelHeader, Problem } from '../components/ui'
import { useData } from '../hooks/useData'
import { human, integer } from '../services/api'
type Metric = { name: string; precision: number; recall: number; f1: number; pr_auc: number | null; false_positive_rate: number | null; confusion_matrix: number[][]; detection_latency_ms: { p50: number; p95: number } }
type EvaluationReport = { dataset: { name: string; records: number; train: number; calibration: number; holdout: number; holdout_positive: number; split: string; label: string; sha256: string }; features: string[]; models: Metric[]; limitations: string[] }
const percent = (value: number | null) => value === null ? '—' : (value * 100).toFixed(1) + '%'
export function Evaluation({ version }: { version: string }) {
  const result = useData<EvaluationReport>('/evaluation', version.split(':')[0])
  const report = result.data
  return <><Heading title="Model evaluation" subtitle="Offline results measured on chronologically held-out synthetic transactions." />
    <Problem error={result.error} />
    {!report ? <Panel><Empty>Evaluation report unavailable.</Empty></Panel> : <>
      <Panel><PanelHeader title="Dataset" detail={report.dataset.split} action={<span className="chip">Synthetic data</span>} />
      <div className="panel-body"><dl className="facts">{[['Events', report.dataset.records], ['Training', report.dataset.train], ['Calibration', report.dataset.calibration], ['Holdout', report.dataset.holdout], ['Positive holdout labels', report.dataset.holdout_positive]].map(([name, value]) =>
        <div key={name}><dt>{name}</dt><dd className="mono">{integer(Number(value))}</dd></div>)}</dl><p className="muted mt-3">{report.dataset.label}</p></div></Panel>
      <div className="split">{report.models.map(m => <Panel key={m.name}><PanelHeader title={m.name} />
        <div className="panel-body"><dl className="facts">{[['Precision', m.precision], ['Recall', m.recall], ['F1', m.f1], ['PR-AUC', m.pr_auc], ['False positive rate', m.false_positive_rate]].map(([name, value]) =>
          <div key={name}><dt>{name}</dt><dd className="mono">{percent(value as number | null)}</dd></div>)}
          <div><dt>Detection latency P50 / P95</dt><dd className="mono">{m.detection_latency_ms.p50.toFixed(3)} / {m.detection_latency_ms.p95.toFixed(3)} ms</dd></div>
        </dl><h3>Confusion matrix</h3><div className="table-scroll"><table><thead><tr><th>Actual</th><th>Predicted normal</th><th>Predicted positive</th></tr></thead>
        <tbody>{m.confusion_matrix.map((row, index) => <tr key={index}><td>{index ? 'Positive' : 'Normal'}</td><td>{row[0]}</td><td>{row[1]}</td></tr>)}</tbody></table></div></div>
      </Panel>)}</div>
      <Panel><PanelHeader title="Features and limitations" /><div className="panel-body"><div className="chips">{report.features.map(name => <span className="chip" key={name}>{human(name)}</span>)}</div><ul className="ml-5 mt-3 list-disc space-y-2 muted">{report.limitations.map(item => <li key={item}>{item}</li>)}</ul></div></Panel>
    </>}
  </>
}
