# FraudGraph project state

The required MVP and the initial 16 phases are complete. The Go service, native TCP/UDP, simulation and import, graph rules, explainable risk, React browser console and WebSocket passed native ARM64 verification. PostgreSQL replay passed on a disposable 17.9 server. The synthetic ML report is generated and visible in the console. The read-only agent passed end-to-end API and Chromium checks with local Ollama and `qwen3:1.7b`. Stopping the temporary daemon verified deterministic fallback.

The repository includes the Compose configuration, GitHub Actions workflow, fixture dataset, project documentation and five-minute demo. The final build baseline is Go 1.27.4. Dates, environment and measured results are in [verification](docs/verification.md), with phase acceptance in [the plan](DEVELOPMENT_PLAN.md).

Compose passed on Linux ARM64 under Lima. An acknowledged TCP event replayed across a service restart and recreation of both service containers with the named PostgreSQL volume. The API returned the original transaction and TCP returned a duplicate ACK.

Phase 17 refined the React console into a compact institutional workstation with local IBM Plex and Source Serif 4 fonts, shared square geometry, a KPI strip, transaction tables with sticky headers, and a model comparison table. The production build, two Chromium smoke tests and Go race checks passed. The browser also verified widths of 360, 390 and 1440 px. Wide tables use horizontal scrolling on phones, and dense graph labels can overlap at fit zoom. See [console verification](docs/verification.md#institutional-workstation-verification).

Alert status is process-local and the platform assumes a single operator and synthetic data. See [security constraints](docs/security.md).

The private GitHub repository is configured as `origin`, with local `main` tracking `origin/main`. Direct Git fetch and push require GitHub authentication in the terminal. Hosted integration and evaluation results are available in the [main-branch CI history](https://github.com/smehuyatina/fraudgraph/actions/workflows/ci.yml?query=branch%3Amain).

The local console served HTTP 200 at `127.0.0.1:8080` on 2026-11-26 with 800 synthetic transactions and 127 active accounts.

The five-minute synthetic investigation walkthrough is in [the demo guide](docs/demo.md).

The Dataset Scanner extension adds resumable local file uploads, dataset previews and persistent background scans. The scanner exposes CSV integrity, banking rules, an Elliptic1 transaction graph and bounded Elliptic2 Research Mode. Chainabuse supports optional per-address approval and a configured budget. The temporary scanner preview is on `127.0.0.1:18082`. The official Elliptic1 archive passed graph reconstruction, explicit baseline training and inference. Elliptic2 Research Mode passed synthetic tests and ran on the three complete official labeled-subset files. Explicit structural training and inference passed on that subset. The earlier Elliptic2 baseline marked all holdout examples suspicious. Version 2 compared 12 structural features against the baseline on the same holdout and now enforces research inference eligibility. The official subset trials were blocked because discrimination and PR-AUC lift missed the acceptance thresholds. Live Chainabuse verification remains open. See [scanner setup and limits](docs/scanner.md).

The Elliptic2 offline context experiment compared 12 structural features with six additional observed-prefix features at 2.23% held-out prevalence. On the coverage-qualified holdout, ROC-AUC was 0.468 and 0.437 respectively, with paired uncertainty spanning zero. See [bounded background verification](docs/verification.md#elliptic2-bounded-background-context-on-2026-11-26).

The full-background offline evaluator can verify the official single-member archive, count incident edges for the frozen 16,000-subgraph sample, and generate a local three-column edge export. Synthetic tests passed for archive integrity, incident counting, fold isolation and export cleanup. All 196,215,606 rows passed CRC and row-count checks. Found 252,472 incident rows, touching 57,874 of 57,874 selected clusters. ROC-AUC was 0.55828 for structure and 0.55072 with full context. See [full-background verification](docs/verification.md#elliptic2-full-background-context-on-2026-11-27).

Elliptic2 chronology remains unverified in the released v1 schema. The temporal audit checked all five CSV headers, publisher metadata and the authors' reference code. The Elliptic1 control reproduced the scanner's chronological split and holdout metrics on the complete official archive. See [temporal provenance audit](docs/verification.md#elliptic-temporal-provenance-audit-on-2026-11-27).

Four directed neighbor features raised the Elliptic2 full-context point estimates to ROC-AUC 0.58214 and PR-AUC 0.02978 on the same holdout. Both paired difference intervals included zero. The candidate remains offline. See [directed neighbor verification](docs/verification.md#elliptic2-directed-neighbor-features-on-2026-11-27).

At a fixed review budget of 160 on a separately reserved cluster-disjoint holdout, the full-context model found 3 suspicious subgraphs and the neighbor candidate found 7. The paired precision-difference interval reached zero. See [fixed review budget verification](docs/verification.md#elliptic2-fixed-review-budget-on-2026-11-27).

The larger independent Elliptic2 reserve yielded 17 suspicious subgraphs for each model at 800 reviews. The neighbor candidate missed the predeclared precision criterion and remains offline. See [larger validation](docs/verification.md#elliptic2-larger-fixed-budget-validation-on-2026-11-27).

Graph Explorer has a dark directed canvas and an element inspector with exact account and transaction records, in-graph endpoint navigation and accessible selection controls. Production build and Chromium verification covered desktop and mobile layouts. See [Graph Explorer verification](docs/verification.md#graph-explorer-element-inspector-on-2026-11-27).

Graph Explorer also supports account-neighborhood focus and page-local Back and Forward navigation for the selected record and applied filters. See [graph exploration history](docs/verification.md#graph-exploration-history).

A Graph Explorer link restores an exact account or transfer and the applied filters. Shared transfers can occupy one slot in the bounded graph response when they satisfy its scope. See [direct graph links](docs/verification.md#direct-links-to-graph-records).

Graph Explorer can find the shortest directed path within the current graph and open each contributing transfer from the path list. See [directed paths](docs/verification.md#directed-paths-between-accounts).

The path panel also offers strict time ordering and displays the source timestamp on each step. See [chronological paths](docs/verification.md#chronological-paths-between-accounts).

Graph links and local history can restore the path request and the selected step, with the route recalculated from the current view. See [shareable transfer paths](docs/verification.md#shareable-transfer-paths).

Graph Explorer exports fixed JSON and CSV path reports with ordered transaction facts and graph provenance. See [fixed path reports](docs/verification.md#fixed-path-reports).

The optional Go CLI built a full Elliptic2 bidirectional disk index. It verified 196,215,606 source rows and matched all incoming and outgoing records for 57,874 reference clusters. The published index took 9.42 GB and is available through the local CLI. See [disk index verification](docs/verification.md#elliptic2-disk-index-on-2026-11-27).

Data Scanner and Blockchain Intelligence can query that index by cluster ID in either direction. The local API matched 181 edge rows for one high-degree cluster with the audited incident projection. Chromium verified pagination, 64-bit ID handling and empty results on desktop and mobile widths. The preview at `127.0.0.1:18082` uses the full index. See [scanner lookup verification](docs/verification.md#elliptic2-scanner-neighborhood-lookup-on-2026-11-27).

Selecting a cluster in an Elliptic2 research result can now open its indexed neighborhood. A direct Blockchain Intelligence link restores the exact cluster and starts with outgoing edges. The panel displays the configured background source, format version and CRC32. Desktop and mobile Chromium verified the transition on the full local index. See [cluster link verification](docs/verification.md#elliptic2-research-cluster-links-on-2026-11-27).

Indexed edge rows now link from source clusters to outgoing pages and from target clusters to incoming pages. Data Scanner and Blockchain Intelligence links preserve the cluster, direction and page across reload and browser history. The full live index passed desktop and mobile Chromium checks. See [indexed edge navigation verification](docs/verification.md#elliptic2-indexed-edge-navigation-on-2026-11-30).

The scanner and Graph Explorer release candidate passed clean dependency installs and local CI-equivalent checks, including the PostgreSQL-backed Go suite. The 58-file candidate was published as `5193e1f` in [draft PR #2](https://github.com/smehuyatina/fraudgraph/pull/2). The hosted integration and evaluation checks passed for both push and pull request. The draft awaits review. See [release candidate verification](docs/verification.md#scanner-and-graph-explorer-release-candidate-on-2026-11-30).

Graph Explorer uses a solid canvas and animates viewport controls, selection emphasis and inspector changes. Alert evidence shows the recorded detector explanation and the possible risk for each of the five rules. Chromium verified the updated interface with live synthetic demo data on desktop and mobile, including reduced motion. The update is included in [draft PR #2](https://github.com/smehuyatina/fraudgraph/pull/2) at `144c410`, with all hosted checks passing. See [graph motion and alert verification](docs/verification.md#graph-motion-and-alert-explanations-on-2026-12-02).

Final release review verified the downloaded GitHub archive at `144c410`. All 123 committed file contents matched the local review candidate. The build, browser suite, Go checks and documented launcher passed on the archive. [PR #2](https://github.com/smehuyatina/fraudgraph/pull/2) is open and ready for review, with four successful hosted checks and no merge conflicts.

The final Computer Networks polish adds Overview demo controls, observable TCP message outcomes, explicit rule thresholds and an Agent Activity panel. The five-minute runbook uses a three-transfer synthetic cycle and a duplicate after reconnect. The browser and Ollama checks ran locally. The full Elliptic2 lookup was verified from the existing indexed preview. Starting a fresh indexed process requires a complete index directory. See [final polish verification](docs/verification.md#computer-networks-presentation-polish-on-2026-12-02).

Opening Elliptic2 from Overview or Blockchain Intelligence now loads the first 50 incoming records for cluster 23650 automatically when the index is configured. The result table precedes the lookup form. Verified on the running full index at desktop and mobile widths.

The console uses a grayscale palette. Graph Explorer draws animated white pulses in the direction of visible transfers, emphasizes selected paths and spaces groups of up to eight accounts in a circle. The overlay respects reduced motion and does not intercept graph controls.

Elliptic2 indexed lookup renders a directed graph for the current result page. Parallel transfers share an arrow and retain their transaction IDs in the inspector. Selecting a cluster offers incoming and outgoing lookup links. The durable full index served this view at port 18128.

Graph Explorer can switch from transaction data to the complete local Elliptic2 index. The default cluster view loads both directions, with up to 50 rows per direction per page. Cluster search, direction filters and pagination preserve a shareable Graph Explorer URL.

The defense walkthrough passed on a fresh local service using the permanent Elliptic2 index. PostgreSQL replay passed in a disposable container. A synthetic packet capture from an isolated Linux loopback session was decoded with TShark for the Wireshark demonstration.
