import type { GraphData, TraceRequest, Transaction } from '../types'
import { downloadText, type DownloadFormat } from './download'

type GraphPathScope = { focus: string; since: string; until: string; selectedTransfer: string }

function csvCell(value: string | number | null) {
  let field = String(value ?? '')
  if (typeof value === 'string' && /^[=+\-@\t\r\n]/.test(field)) field = "'" + field
  return /[",\r\n]/.test(field) ? '"' + field.replaceAll('"', '""') + '"' : field
}

export function exportGraphPath(format: DownloadFormat, request: TraceRequest, graph: GraphData, path: Transaction[], scope: GraphPathScope) {
  const report = {
    schema_version: 1,
    exported_at: new Date().toISOString(),
    graph: {
      revision: graph.revision, as_of: graph.as_of,
      focus_account: scope.focus || null, since_utc: scope.since || null, until_utc: scope.until || null,
      visible_transfers: graph.edges.length,
    },
    path: {
      source: request.source, destination: request.target, order: request.order,
      selected_transfer_id: path.some(transfer => transfer.id === scope.selectedTransfer) ? scope.selectedTransfer : null,
      steps: path.map((transfer, index) => ({
        step: index + 1, transaction_id: transfer.id, sender: transfer.sender, receiver: transfer.receiver,
        amount_minor: transfer.amount_minor, currency: transfer.currency, timestamp: transfer.timestamp, status: transfer.status,
      })),
    },
  }
  let output: string
  if (format === 'csv') {
    const header = ['schema_version', 'exported_at', 'graph_revision', 'graph_as_of', 'focus_account', 'since_utc', 'until_utc',
      'visible_transfers', 'path_source', 'path_destination', 'path_order', 'selected_transfer_id',
      'step', 'transaction_id', 'sender', 'receiver', 'amount_minor', 'currency', 'timestamp', 'status']
    const context = [report.schema_version, report.exported_at, report.graph.revision, report.graph.as_of,
      report.graph.focus_account, report.graph.since_utc, report.graph.until_utc, report.graph.visible_transfers,
      report.path.source, report.path.destination, report.path.order, report.path.selected_transfer_id]
    const rows = report.path.steps.map(step => [...context, step.step, step.transaction_id, step.sender, step.receiver,
      step.amount_minor, step.currency, step.timestamp, step.status])
    output = [header, ...rows].map(row => row.map(csvCell).join(',')).join('\r\n') + '\r\n'
  } else {
    output = JSON.stringify(report, null, 2) + '\n'
  }
  downloadText('fraudgraph-path-' + request.source + '-' + request.target + '-r' + graph.revision + '.' + format, output, format)
}
