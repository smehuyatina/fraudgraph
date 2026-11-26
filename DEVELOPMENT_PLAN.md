# FraudGraph development plan

The primary acceptance path is TCP input → deduplicated Go processing → directed in-memory graph → deterministic evidence and risk → WebSocket-driven browser dashboard. UDP carries telemetry. Optional integrations follow the core.

| Phase | Effort and rationale | Files and prerequisites | Acceptance |
| --- | --- | --- | --- |
| 01 Architecture and repository initialization | MAX · Trust boundaries, consistency and deployment | AGENTS.md, plan, ARCHITECTURE.md, backend/cmd · Go | Health check and runnable scaffold |
| 02 Backend models and transaction processing | MEDIUM · Data contracts and concurrency | backend/internal/models, processing · 01 | Validation, bounded queue and concurrent idempotency |
| 03 TCP/UDP networking | HIGH · Framing, deadlines and sequence tracking | backend/internal/networking, cmd · 02 | Real sockets, ACKs, saturation and loss tests |
| 04 Synthetic simulator | MEDIUM · Deterministic fixtures and controls | backend/internal/simulator, datasets · 03 | TCP simulation, seeded scenarios, CSV/JSON import |
| 05 Graph structures and algorithms | HIGH · Traversal and graph semantics | backend/internal/graph · 02 | Indexed adjacency, SCC, communities and PageRank |
| 06 Deterministic detections | MAX · Temporal correctness, bounded work and signal quality | backend/internal/detection · 05 | Five evidence-backed rules with correctness tests |
| 07 Explainable risk | HIGH · Correlation, history and configurability | backend/internal/risk · 06 | Risk categories, contributions and validated config |
| 08 REST API and WebSocket | HIGH · Auth, real-time fan-out and input limits | backend/internal/api, middleware, cmd · 03–07 | Documented secured API and update stream |
| 09 Frontend dashboard | MEDIUM · Data UI and simulations | frontend · 08 | Operational dashboard, monitors, alerts, account and simulation views |
| 10 Interactive Graph Explorer | HIGH · Filtering, layout and evidence inspection | frontend/src/pages · 09 | Cytoscape graph with direction, time filters and selection |
| 11 Persistent storage | HIGH · Durable ACKs, restart and reset consistency | backend/internal/storage, cmd, Compose · 02 | PostgreSQL persistence and replay |
| 12 Machine learning | HIGH · Causal features and chronological evaluation | ml-engine, datasets · 06 | Reproducible evaluation and read-only metrics |
| 13 Optional AI investigations | HIGH · Tool safety and evidence validation | backend/internal/investigation, ai-agent, frontend · 08 | Evidence baseline, optionally constrained Ollama calls |
| 14 Integration testing and benchmarking | HIGH · Cross-component and load verification | backend tests, scripts, frontend tests, CI · 09–13 | Race, socket, browser and measured benchmark results |
| 15 Security and architecture audit | MAX · Trust boundaries and resource bounds | docs/security.md and affected code · 14 | Audit controls and disclose remaining gaps |
| 16 Documentation and demonstration | MEDIUM · Runnable instructions and reproducible demo | README, docs, datasets · 14–15 | Installation, protocol, API, algorithms and five-minute demo |
| 17 Institutional workstation refinement | MEDIUM · Shared visual tokens and presentation changes | Frontend styles, shared UI and analytical views · 16, existing React/Recharts/Cytoscape, local OFL fonts | Square panels, compact analytical tables and controls, locally loaded typography, browser and Go regression checks |

## Phase results

- 01 complete. Go build/tests and executable HTTP health probe passed on macOS arm64. Selected a modular monolith with optional integrations. Node is present without npm in PATH. Docker CLI cannot reach its daemon. Next: MEDIUM.
- 02 complete. Concurrent idempotency, conflicting IDs, validation and capacity tests passed with the race detector. The processor serializes durable writes and bounds admission. Next: HIGH.
- 03 complete. Race tests passed on real sockets. Verified TCP authorization, duplicate ACK and frame bounds, plus UDP gap correction. Public deployments need qualified transport and perimeter controls. Next: MEDIUM.
- 04 complete. Simulator race tests passed through TCP for start, pause, resume and reset. Seeded generation and label rejection passed. Generated an 800-event dataset with separate labels. Next: HIGH.
- 05 complete. Graph tests passed for settled directed adjacency, failed-event history, strongly connected components, label propagation and PageRank. Next: MAX for bounded temporal detection.
- 06 complete. Five scenario tests and temporal cycle correctness tests passed. Search limits trade recall under dense workloads for predictable work. Next: HIGH.
- 07 complete. Tests passed for correlated-feature suppression, contribution points, configured weights and risk bands. Historical signals use a non-overlapping period. Next: HIGH.
- 08 complete. Fixed a WebSocket library API mismatch. Full race suite passed after the correction, including real WebSocket authentication, origin rejection, revision updates, pagination and label rejection. One endpoint snapshot cache is keyed by processor revision. Next: MEDIUM.
- 09 complete. Corrected TypeScript navigation inference, used an official ARM64 Node distribution to resolve the embedded runtime’s library-signing restriction, and fixed overlapping Go mux patterns found on launch. Production build passed and 800 fixture events were accepted through the real API and TCP service. Next: HIGH.
- 10 complete. TypeScript and production build passed with separate overview and graph chunks. Browser interaction verification is the next MVP gate. Next: HIGH.
- MVP gate passed before 11. Two Playwright tests passed against the production frontend and native Go service. Browser checks covered 800 event import, live views, graph selection and zoom, evidence, alert workflow, health telemetry, simulation controls and mobile width.
- 11 complete. Race suite passed. Native PostgreSQL 17.9 accepted a single writer, persisted an event, replayed it after reconnect, deduplicated the retry and cleared storage on reset. Compose config validated. Container launch was unverified at this phase. Next: HIGH.
- 12 complete. Generated the SHA-identified 800-event evaluation artifact from the improved role-based synthetic generator and passed temporal leakage tests. FastAPI served the measured report, Go tests passed and the frontend built. See datasets/model-evaluation.json for actual holdout metrics. Next: HIGH.
- 13 complete. Race tests passed with a protocol mock for successful tools, blocked commands, fixed account scope and rejected fabricated output. The live installed Ollama model used the deterministic fallback. Successful assisted output from that installed model is unverified. Next: HIGH.
- 14 complete. Go vet, full native race tests, two Playwright tests and three-sample benchmarks passed. GitHub Actions workflow added. See docs/verification.md for measured throughput, graph/detector latency and allocations. Next: MAX.
- 15 complete. The audit added same-origin mutation checks, static content restrictions, reset/backpressure regression tests and commit-derived throughput. A test-fixture race was corrected. GO-2026-6859 in Go 1.27.3 was resolved by pinning 1.27.4. Patched govulncheck, npm audit, pip-audit, browser smoke tests and Linux ARM64 cross-build passed. Next: MEDIUM.

- 16 complete. Ran the documented native launch, TCP/UDP demo, 800-event import and evaluation endpoint checks. Repeated the final PostgreSQL-backed race tests, browser smoke tests, Python regression and Compose configuration check. Final benchmarks use Go 1.27.4. Next: container runtime verification when a Docker daemon is available (MEDIUM).

- Post-MVP Compose verification complete (MEDIUM, one agent). Built and ran the repository stack on Docker Engine 29.10.1, Linux ARM64. One TCP event survived restart of FraudGraph and subsequent recreation of both containers on the named PostgreSQL volume. Verified exact API fields, one database row, duplicate ACKs and recovery of a UDP sequence gap. Next: live tool-assisted Ollama verification (MEDIUM).

- Post-MVP live Ollama verification complete (MEDIUM, one agent). The initial live model call supplied an account argument and fell back as designed. Updated the selection prompt to keep the server-owned account out of the prompt and require empty arguments. Verified `ollama_assisted`, exact risk tool evidence, Chromium rendering, and deterministic output after the isolated Ollama daemon stopped. Next: run the GitHub Actions workflow on a configured remote (MEDIUM).

- 17 complete (MEDIUM, one agent). Local Plex and Source Serif 4 loaded in the production console. Passed the build, both Playwright tests and the Go race suite. Chromium verified 32 px transaction rows, sticky headers, sort indicators, keyboard focus and eight views from 360 px to 1440 px. Fixed clipped chart timestamps and transient chart overflow during resizing. Wide tables scroll within their panels, and dense graph labels can overlap at fit zoom. See [verification](docs/verification.md#institutional-workstation-verification). Next: verify the GitHub Actions workflow on the configured remote (MEDIUM).

- GitHub CI baseline complete (MEDIUM, one agent). Added the workflow to `main` at `583d23d`. The [hosted run](https://github.com/smehuyatina/fraudgraph/actions/runs/45825783809) passed `integration` and `evaluation`. Imported the verified Git bundle and linked local `main` to `origin/main` with all 84 working files preserved. Restarted the local demo and verified HTTP 200, 800 synthetic transactions and 127 active accounts. Direct Git access requires terminal authentication.

- Workstation publication checks (MEDIUM, one agent). Re-ran `npm run build`, both Playwright tests, `go vet ./...` and `go test -race -count=1 ./...` on macOS ARM64. All passed. The release acceptance checks are the hosted `integration` and `evaluation` jobs for the [workstation commit on main](https://github.com/smehuyatina/fraudgraph/actions/workflows/ci.yml?query=branch%3Amain).

## Future work

- Calibrate rules and false-positive handling with a properly authorized dataset before any real-data use.
- Add independent operator roles, durable workflow events, TLS deployment configuration and an audit trail.
- Profile long-running high-rate sessions, then consider incremental snapshot maintenance or an optional Neo4j adapter.
- Expand benchmark sizes and alert evaluation. Add a model-quality acceptance gate before enabling supervised learning.
