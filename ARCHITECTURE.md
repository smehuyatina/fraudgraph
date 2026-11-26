# Architecture

A single Go process owns transaction ingestion and the in-memory analytical state. TCP carries framed financial events and acknowledges them after validation and commit. UDP carries disposable telemetry with independent sequence accounting. A bounded ingestion queue and bounded connection count provide backpressure. The graph uses directed adjacency indexes. The web tier reads bounded snapshots and signals changes over a same-origin WebSocket.

PostgreSQL is the optional transaction source of record. Its committed events rebuild the in-memory state on start. Python evaluation is offline-first and isolated from the write path. Ollama, when configured, receives a bounded set of account-scoped tool outputs. Users can investigate from the evidence report without Ollama.

Amounts use integer minor units and volumes are grouped by currency. The simulator and labels are synthetic. Rules produce evidence-backed indicators and configurable heuristic risk points. Evaluation labels are stored separately from transaction records and excluded from detector features.

Key risks are late event ordering, duplicate retries, resource exhaustion, currency mixing, synthetic data leakage and alert correlation. Bound graph snapshots and traversal, explicitly order temporal edges, commit durably before acknowledging, group amounts by currency and expose correlated risk suppression. Default to loopback while transport and authentication boundaries are configured.

## Interfaces and lifecycle

`cmd/fraudgraph` owns startup, signal handling, listeners and shutdown. `processing.Processor` validates, deduplicates and commits through a bounded worker queue. `storage.Postgres` uses a dedicated writer lease and replays committed transactions at startup. `networking.Network` owns the TCP frame and UDP datagram listeners. The simulator and HTTP import use the same TCP protocol as external producers.

`api.Server` builds an immutable analytical view from a processor revision. `graph.Graph` provides directed indexes and topology. `detection.Analyze` produces event-time evidence. `risk.Calculate` combines grouped, weighted contributions. React fetches these bounded views and listens for WebSocket revisions and network samples. The Python process generates a report artifact with a chronological split and serves it read-only if needed. Ollama tool selection and its structured report emphasis are optional and account-scoped.

The React console drives its typography, spacing, geometry and surfaces from CSS tokens. Vite packages the licensed WOFF2 assets with the same-origin frontend. The transaction table reflects the sort order selected through the API, including descending amounts within each currency group. Recharts draws the transaction series and Cytoscape renders the interactive view of the bounded graph snapshot.

See [the networking protocol](docs/networking.md) for frame and sequence details.
