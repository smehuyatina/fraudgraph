import { Empty, Heading, Panel, PanelHeader, Problem } from '../components/ui'
import { useData } from '../hooks/useData'
import { human, integer } from '../services/api'
type Metric = { name: string; precision: number; recall: number; f1: number; pr_auc: number | null; false_positive_rate: number | null; confusion_matrix: number[][]; detection_latency_ms: { p50: number; p95: number } }
type EvaluationReport = { dataset: { name: string; records: number; train: number; calibration: number; holdout: number; holdout_positive: number; split: string; label: string; sha256: string }; features: string[]; models: Metric[]; limitations: string[] }
const percent = (value: number | null) => value === null ? '—' : (value * 100).toFixed(1) + '%'
const holdoutMetrics = [
  ['Precision', 'precision'],
  ['Recall', 'recall'],
  ['F1', 'f1'],
  ['PR-AUC', 'pr_auc'],
  ['False positive rate', 'false_positive_rate'],
] as const

export function Evaluation({ version }: { version: string }) {
  const result = useData<EvaluationReport>('/evaluation', version.split(':')[0])
  const report = result.data
  return <><Heading research title="Model evaluation" subtitle="Offline results measured on chronologically held-out synthetic transactions." />
    <Problem error={result.error} />
    {!report ? <Panel><Empty>Evaluation report unavailable.</Empty></Panel> : <>
      <Panel><PanelHeader title="Dataset" detail={report.dataset.split} />
      <div className="panel-body"><dl className="facts dataset-facts">{([['Events', report.dataset.records], ['Training', report.dataset.train], ['Calibration', report.dataset.calibration], ['Holdout', report.dataset.holdout], ['Positive holdout labels', report.dataset.holdout_positive]] as const).map(([name, value]) =>
        <div key={name}><dt>{name}</dt><dd className="mono">{integer(value)}</dd></div>)}</dl><p className="muted">{report.dataset.label}</p></div></Panel>
      <Panel><PanelHeader title="Holdout metrics" />
        <div className="table-scroll" role="region" aria-label="Holdout model comparison" tabIndex={0}><table>
          <thead><tr><th scope="col">Metric</th>{report.models.map(model => <th className="numeric" scope="col" key={model.name}>{model.name}</th>)}</tr></thead>
          <tbody>
            {holdoutMetrics.map(([label, key]) => <tr key={key}><th scope="row">{label}</th>
              {report.models.map(model => <td className="numeric mono" key={model.name}>{percent(model[key])}</td>)}
            </tr>)}
            <tr><th scope="row">Detection latency P50 / P95</th>{report.models.map(model => <td className="numeric mono" key={model.name}>{model.detection_latency_ms.p50.toFixed(3)} / {model.detection_latency_ms.p95.toFixed(3)} ms</td>)}</tr>
          </tbody>
        </table></div>
      </Panel>
      <div className="split">{report.models.map(m => <Panel key={m.name}><PanelHeader title={m.name} detail="Confusion matrix" />
        <div className="table-scroll"><table><thead><tr><th>Actual</th><th className="numeric">Predicted normal</th><th className="numeric">Predicted positive</th></tr></thead>
        <tbody>{m.confusion_matrix.map((row, index) => <tr key={index}><th scope="row">{index ? 'Positive' : 'Normal'}</th><td className="numeric mono">{row[0]}</td><td className="numeric mono">{row[1]}</td></tr>)}</tbody></table></div>
      </Panel>)}</div>
      <Panel><PanelHeader title="Features and limitations" /><div className="panel-body"><div className="chips">{report.features.map(name => <span className="chip" key={name}>{human(name)}</span>)}</div><ul className="ml-5 mt-3 list-disc space-y-2 muted">{report.limitations.map(item => <li key={item}>{item}</li>)}</ul></div></Panel>
    </>}
  </>
}
