# Security and architecture review

FraudGraph is a single-operator MVP for synthetic data. It defaults to loopback for HTTP, TCP and UDP. Compose publishes ports only on the host loopback. HTTP and TCP listeners bound beyond loopback require separate configured tokens. Keep TCP and HTTP behind TLS termination on trusted networks for any deployment beyond the local demo.

| Boundary | Control |
| --- | --- |
| REST and WebSocket | Optional single shared API token, same-origin browser mutations and WebSocket upgrades, bounded headers and request bodies, deadlines, token-bucket throttling and capped WebSocket sessions. Production frontend serves a restricted content security policy. |
| TCP ingestion | Length-prefixed messages, strict JSON schema, per-connection deadlines, capped connections and bounded worker queue. Durable storage commits before acknowledgement. Recovery from interrupted delivery uses the same ID and payload. |
| UDP telemetry | Datagram and stream admission bounds, validated counters and a bounded reordering window. Received telemetry is untrusted. Financial state and the displayed commit-derived throughput use the authoritative Go processor. |
| Simulation reset | Stops the simulator, excludes concurrent imports and alert mutations, and advances the processor generation so pre-reset queued events cannot repopulate the dataset. Reset clears the configured application dataset, including persisted transactions. |
| PostgreSQL | Parameterized statements and a single writer lease tied to a dedicated connection. Use a dedicated database and restricted account. Persistent transaction rows are replayed at startup. |
| Investigation | Tool scope follows a fixed account. The client uses a loopback destination, inhibits redirects, bounds calls and accepts an allowlisted output. Keep Ollama's cloud features disabled at the daemon. |
| ML | Synthetic labels are separate and excluded from features, fit and threshold calibration. Features are constructed causally. Model results are offline measurements and have no role in enforcement. |

Remaining constraints include one shared user role, trusted local administrators, plaintext listeners, absent user/audit logging and no availability guarantees. UDP can be spoofed by a peer on an exposed network. Configure perimeter limits or keep UDP private. PostgreSQL lease loss requires a service restart for replay and reconciliation. Alerts and workflow statuses are process-local. The transaction capacity is 50,000 per active dataset and detector windows advance with event time. The graph and evidence are intentionally bounded and incomplete for dense or high-velocity workloads.

Patched the Go build baseline after an advisory affected the previous toolchain. See [GO-2026-6859](https://pkg.go.dev/vuln/GO-2026-6859).
