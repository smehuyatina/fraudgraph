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

## Uploaded dataset workflow

The Go scanner runs alongside the existing deterministic processor. The browser creates a manifest before writing chunks to private numbered files. Each committed offset, checksum and scan transition is written via an atomic metadata replacement. A bounded worker pool runs scans without modifying the live transaction processor. The existing same-origin and token rules protect scanner routes and WebSocket status. The store locks its directory against concurrent server processes. Banking uses the existing graph, detection and risk packages. Elliptic modes use transaction or cluster semantics with their own resource limits. Chainabuse receives one normalized public address per explicit approval. See [Data Scanner](docs/scanner.md).

Elliptic2 candidate and baseline models share the same component partition. Their feature scaling and fitting use training data, calibration selects an operating threshold and the holdout determines research inference eligibility. The scanner applies the same eligibility rule when queuing and executing model inference.

The optional Elliptic2 context evaluator runs in Python outside the Go service. It streams a bounded prefix or the full background-edge ZIP and reports coverage, partition counts, source provenance and paired metrics. The full-file path verifies the source row count and member CRC and can export incident rows to a local file without extracting the original CSV. Shared-cluster components stay within one fold.

The directed neighbor evaluator uses the verified incident CSV and requires the original full-context report. It checks source hashes and reproduces the partition and baseline before comparing aggregate neighbor features. The report stays in the offline research workflow.

The optional Go `ellipticindex` tool builds a local index directly from the ZIP64 background edge archive. It keeps bounded sorted runs and merges them into separate outgoing and incoming adjacency files. The files store 24-byte little-endian edge records and a sampled cluster key every 4,096 rows. Opening an index reads the key directories and leaves the adjacency records on disk. A lookup searches one sampled interval and reads at most the requested page plus one edge. The index is published as a private directory after ZIP CRC, exact row count and merge counts pass.

The local server can open a configured Elliptic2 index once at startup for read-only neighborhood requests. The API uses the shared token, rate limit and deadline and reads one direction for one cluster per request. JSON IDs are decimal strings and each API response contains at most 1,024 edges. The scanner and Blockchain Intelligence pages request one 50-row page at a time. Their URL fragment carries the selected cluster, direction and row offset. Index ownership belongs to the server process and is independent of transaction ingestion, scan jobs and inference.

Research Mode links carry a cluster ID as a decimal string in the Blockchain Intelligence fragment. The browser checks index status before requesting the first outgoing page. The indexed panel displays source information from the manifest. The research report continues to show its own uploaded edge source.

## Presentation controls and observable activity

Overview delegates the fixed synthetic import and live generator to their existing API routes. Its Elliptic2 shortcut opens an independent indexed lookup on cluster 23650. TCP outcome counters and the 32-event history belong to the network service and reach the console through the same HTTP and WebSocket snapshots as UDP telemetry. The history is in memory and records transaction IDs only when they match the transaction ID format.

Ollama selects tools scoped to one account. After its initial selection, the model can request up to two unused read-only tools in one additional round. The server enforces a 42-second overall model deadline. The investigation API labels actual model-selected actions separately from evidence reads used to render the deterministic fallback.
