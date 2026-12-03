export type Level = 'LOW' | 'MEDIUM' | 'HIGH' | 'CRITICAL'
export type Page<T> = { items: T[]; total: number; offset: number; limit: number }
export type Feature = { name: string; group: string; weight: number; points: number; evidence_ids?: string[]; explanation: string }
export type Risk = { points: number; level: Level; features: Feature[] }
export type Account = { id: string; risk: Risk; incoming: number; outgoing: number; counterparties: number }
export type Finding = { id: string; type: string; accounts: string[]; transactions: string[]; evidence: Record<string, unknown>; detected_at: string; risk_contribution: number; explanation: string }
export type Alert = Finding & { severity: Level; status: string }
export type Transaction = {
  id: string; sender: string; receiver: string; amount_minor: number; currency: string; timestamp: string;
  type: string; source_country: string; destination_country: string; device_id: string; status: string;
  risk_points: number; risk_level: Level; alert_ids: string[] | null
}
export type AccountDetails = { account: Account; related_accounts: string[]; detections: Finding[]; incoming_minor_by_currency: Record<string, number>; outgoing_minor_by_currency: Record<string, number> }
export type OverviewMetrics = {
  total_transactions: number; volume_minor_by_currency: Record<string, number>; transactions_per_second: number;
  active_accounts: number; suspicious_accounts: number; critical_alerts: number; risk_distribution: Record<Level, number>;
  timeline: { time: string; transactions: number; flagged: number }[]
}
export type Network = {
  transactions_per_second: number; tcp_connections: number; tcp_messages_received: number; udp_packets_received: number; udp_expected: number;
  tcp_listening: boolean; tcp_port: number; tcp_accepted: number; tcp_rejected: number; tcp_duplicates: number; tcp_retries: number;
  tcp_events: { at: string; kind: string; transaction_id?: string }[];
  udp_missing: number; udp_loss_percent: number; udp_out_of_order: number; network_errors: number;
  active_workers: number; queued: number; committed: number; processing_latency_ms: number; telemetry_received_at: string | null;
  telemetry: { stream: string; sequence: number; healthy: boolean; latency_ms: number; active_workers: number; transactions_per_second: number }
}
export type SimulationConfig = { accounts: number; rate: number; seed: number; scenario: string; start_at?: string }
export type SimulationState = { status: string; sent: number; config: SimulationConfig; error?: string }
export type Investigation = { mode: string; account: Account; evidence: Finding[]; summary: string; tool_calls?: { name: string; source: string; status: string; evidence?: unknown }[]; limitations?: string[] }
export type GraphNode = Account & { community: string; degree: number; page_rank: number }
export type GraphData = { nodes: GraphNode[]; edges: Transaction[]; total_accounts: number; revision: number; as_of: string }
export type TraceOrder = 'directed' | 'chronological'
export type TraceRequest = { source: string; target: string; order: TraceOrder }
