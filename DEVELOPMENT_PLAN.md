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

- Workstation publication complete (MEDIUM, one agent). Re-ran `npm run build`, both Playwright tests, `go vet ./...` and `go test -race -count=1 ./...` on macOS ARM64. Squash-merged 17 files in PR #1. Both [hosted release checks](https://github.com/smehuyatina/fraudgraph/actions/runs/45831543683) passed on `main` at `d9dda5f`. A verified bundle fast-forwarded local `main` and `origin/main` after a byte-for-byte comparison of the 17 files. The checkout retains its executable launcher bit. The published README starts the launcher with Bash.

## Future work

- Calibrate rules and false-positive handling with a properly authorized dataset before any real-data use.
- Add independent operator roles, durable workflow events, TLS deployment configuration and an audit trail.
- Profile long-running high-rate sessions, then consider incremental snapshot maintenance or an optional Neo4j adapter.
- Expand benchmark sizes and alert evaluation. Add a model-quality acceptance gate before enabling supervised learning.

## Dataset scanner extension

| Phase | Result | Effort |
| --- | --- | --- |
| Inspection, upload, dataset recognition and library | Added private disk storage, bounded offset-based uploads, previews, checksums, deletion and browser integration. CSV schemas are sampled. JSON and Parquet have limited format support. | HIGH |
| Scan job engine and console | Added persistent queued and terminal status, cancellation, capped workers, authenticated WebSocket progress and history. | HIGH |
| Elliptic1 and Elliptic2 research | Added a bounded transaction graph and a reproducible cluster-subgraph profile. Graph reconstruction uses the provided files and preserves source labels. Verified the full official Elliptic1 archive, the three complete official labeled-subset files for Elliptic2 and nonempty official subgraphs. | HIGH |
| Chainabuse | Added manual and uploaded-CSV screening, explicit approval, persistent monthly request count and provider cooldown. Tested HTTP behavior with a local mock. | HIGH |
| Banking, evidence and reports | Reused the current Go rules and scorer with mapped CSV transactions. Added evidence, CSV and JSON exports and a browser print view for PDF. | HIGH |
| Versioned Elliptic1 model | Added explicit training, temporal calibration and holdout evaluation, artifact registry and separate inference. Verified on the official release. | HIGH |
| Versioned Elliptic2 model | Added explicit structural training on a stratified sample, cluster-disjoint validation and compatible inference. Official data exposed weak discrimination and all-positive calls at the selected threshold. | HIGH |
| Elliptic2 inference eligibility | Implemented a matched holdout comparison for 12 structural features and the original baseline. Both official-subset trials missed the discrimination and PR-AUC requirements. The API and console blocked the candidates while retaining the evaluation reports. | HIGH |
| Bounded background context and natural prevalence | Added a reproducible offline evaluator and ran 256 MiB and 512 MiB source prefixes. The population cohort lacked coverage. A coverage-first holdout at 2.23% prevalence supported a paired comparison. ROC-AUC was 0.468 with structure and 0.437 with prefix context, with a confidence interval spanning zero. | HIGH |
| Full incident-edge context | Added bounded ZIP streaming with CRC and exact row-count checks, directional incident coverage and a local edge projection. Verified the frozen population split and the evaluator on synthetic input. All 196,215,606 rows passed CRC and row-count checks. Found 252,472 incident rows, touching 57,874 of 57,874 selected clusters. ROC-AUC was 0.55828 for structure and 0.55072 with full context. | HIGH |
| Temporal provenance audit | Checked the Elliptic2 v1 release, its five CSV headers and the authors' implementation. The public timestamp-column and bin-order mapping remains unresolved. An isolated Elliptic1 run reproduced the existing chronological holdout using all 49 documented timesteps. | HIGH |
| Directed neighbor evaluation | Reused the verified incident projection and reproduced the context baseline on the frozen split. Four neighbor features raised ROC-AUC to 0.58214 and PR-AUC to 0.02978. Both paired intervals included zero, and the candidate stayed below inference acceptance thresholds. | HIGH |
| Fixed investigation budget | Kept the original training and calibration groups and reserved 3,200 subgraphs outside the two earlier offline cohorts and their shared-cluster components. At 160 reviews, the full-context model found 3 suspicious subgraphs and the candidate found 7. The paired precision difference interval reached zero. | HIGH |
| Larger fixed-budget validation | Reserved 16,000 fresh subgraphs and predeclared a +1 percentage-point useful precision gain. Both models found 17 suspicious subgraphs at 800 reviews, and the paired interval reached −1.125 percentage points. The candidate remains offline. | HIGH |
| Graph Explorer element inspector | Added a dark canvas, selected-neighborhood emphasis, bounded parallel arcs and inspectable account and transaction records. Browser verification covered exact transfer navigation, canvas clicks and mobile reflow. | HIGH |
| Graph Explorer navigation history | Added in-graph account-neighborhood focus and bounded Back and Forward navigation. Browser checks covered restoration of the record and UTC filter, branching and touch navigation. | MEDIUM |
| Graph Explorer direct links | Added links that restore a selected element and applied filters. Older transfers can occupy one bounded response slot. Verified new tabs, clipboard fallback, unlisted transfers and mobile opening. | MEDIUM |
| Graph Explorer directed paths | Added shortest directed path search over the loaded transfers, exact step inspection and path fitting. Verified forward and reverse paths, a filtered view with no path and mobile rendering. | MEDIUM |
| Graph Explorer chronological paths | Added shortest path search with strictly increasing source timestamps and per-step times. Verified alternate routes, nanosecond precision, equal and reversed timestamps and touch navigation. | MEDIUM |
| Graph Explorer shareable paths | Preserved both endpoints, ordering mode, exact selected step and filters in shareable links. Verified reopening, local history, missing endpoints and mobile highlighting. | MEDIUM |
| Graph Explorer fixed path reports | Added JSON and CSV snapshots with ordered transfer facts, scope and graph revision. Verified precise downloads at desktop and mobile sizes and unchanged files after a graph refresh changed the route. | MEDIUM |
| Full Elliptic2 disk index | Built an optional Go CLI index from all 196,215,606 verified background rows. The index occupied 9.42 GB. Lookups matched all 57,874 reference clusters in both directions, with 475.88 µs p95 for 32-row first pages. | MAX |
| Elliptic2 scanner neighborhood lookup | Added optional read-only startup configuration, a bounded authenticated API and a 50-row cluster lookup panel. The full-index API matched 181 audited rows across five pages. Desktop and mobile Chromium lookup, the 12 existing browser tests and Go race checks passed. | HIGH |
| Research Mode cluster links | Graph and keyboard selection open the selected cluster’s outgoing page in Blockchain Intelligence. The index panel shows the source file, row count, format version and CRC32. Verified reload, Back, exact 64-bit IDs and disabled-index behavior. | MEDIUM |
| Indexed edge navigation | Source and target cells link to outgoing and incoming pages. Shareable links restore the cluster, direction and row offset. The production build, all 13 Chromium tests and Go vet and race checks passed. Chromium also verified navigation, Back and reload against the full index at 1440 px and 390 px. | MEDIUM |

Release candidate verified locally (MEDIUM, one agent). An isolated copy passed a clean frontend dependency install, production build, all 13 Playwright and 13 Python tests, synthetic report generation, and the Go vet and race suite with PostgreSQL 17. Published as `5193e1f` in [draft PR #2](https://github.com/smehuyatina/fraudgraph/pull/2). Both hosted jobs passed on push and on the pull request. Final review results follow. The Elliptic2 temporal holdout requires a documented timestamp column and bin ordering. Live Chainabuse verification needs an authorized API key and explicit approval to spend quota.

## Graph motion and alert explanations

- Complete (MEDIUM, one agent). Added graph viewport and selection transitions, a solid graph background, and plain-language risk explanations beside recorded evidence in alerts. TypeScript, production build, all 14 Playwright tests, Go vet and Go race tests passed. Verified the running demo at 1440 px and 390 px. Reviewed all nine files in an isolated clone and repeated the frontend and Go checks. Published the update through `144c410` in [draft PR #2](https://github.com/smehuyatina/fraudgraph/pull/2); the push and pull-request workflows both passed. Final review results follow.

- Final review complete (MEDIUM, one agent). Compared the GitHub archive at `144c410` with the tested local candidate. All 123 tracked file contents matched. The archive copy of the launcher lacks the executable bit and the documented Bash invocation passed. A clean dependency install, production build, all 14 Playwright tests, Go vet, race tests and the published-source startup check passed. GitHub showed four successful checks and no merge conflicts. [PR #2](https://github.com/smehuyatina/fraudgraph/pull/2) is ready for review. Next: squash-merge the reviewed PR and verify CI on the resulting `main` commit (MEDIUM).

## Computer Networks final presentation polish

Completed locally with medium reasoning effort and one agent. Overview launches synthetic demos and opens a real Elliptic2 cluster lookup. Network Monitor shows socket status and actual message outcomes. Rule evidence includes thresholds and points. Agent activity distinguishes model-selected calls from fallback evidence, with a bounded extra evidence round. The walkthrough, presentation, script and audience questions follow the same synthetic TCP case. Verification and remaining environment checks are recorded in [verification](docs/verification.md#computer-networks-presentation-polish-on-2026-12-02).

Next (MEDIUM, one agent): rerun persistence and the Wireshark capture in environments with a disposable PostgreSQL service and capture permissions. Keep a complete index at a durable local path for restart rehearsal.

Elliptic2 one-click follow-up (LOW, one agent). The default Blockchain Intelligence view opens the same sample as Overview and puts records before search controls. TypeScript, production build and all 17 Chromium tests passed. Live Chromium against port 18082 confirmed 50 records from both routes at 390 px and 1440 px. The durable-index restart check remains open.

Monochrome console and transfer animation (MEDIUM, one agent). Updated shared console colors, scan charts and Graph Explorer. Used a bounded overlay with reduced-motion support. TypeScript, production build and 17 Chromium tests passed. Live preview checks covered moving pixels, selection, mobile zoom and reduced-motion cleanup. Next: collect feedback from the class demo (LOW).

Elliptic2 indexed neighborhood graph (MEDIUM, one agent). Added a monochrome Cytoscape view with transfer animation, cluster navigation, exact transaction IDs and the existing results table. The graph is limited to the current page. TypeScript, Vite and live Chromium checks at 390 px and 1440 px passed. Next (LOW): rehearse the indexed lookup in the demo.

Elliptic2 source in Graph Explorer (MEDIUM, one agent). Reused the indexed neighborhood and its inspector, with both directions enabled by default. Live Chromium on port 18128 verified both directions, pagination, reload and a second cluster at 1440 px and 390 px. TypeScript and production build passed. Next (LOW): include the two-source view in the demo rehearsal.

Defense rehearsal (MEDIUM, one agent). Verified fresh TCP ingestion, circular-flow evidence, a chronological export, two Ollama tool calls and the durable Elliptic2 source in Graph Explorer. PostgreSQL replay passed in a disposable container. Captured and decoded the synthetic TCP exchange in an isolated Linux container because the host loopback capture is permission-limited. Next (LOW): use the timed runbook during the defense.
