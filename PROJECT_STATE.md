# FraudGraph project state

The required MVP and the initial 16 phases are complete. The Go service, native TCP/UDP, simulation and import, graph rules, explainable risk, React browser console and WebSocket passed native ARM64 verification. PostgreSQL replay passed on a disposable 17.9 server. The synthetic ML report is generated and visible in the console. The read-only agent passed end-to-end API and Chromium checks with local Ollama and `qwen3:1.7b`. Stopping the temporary daemon verified deterministic fallback.

The repository includes the Compose configuration, GitHub Actions workflow, fixture dataset, project documentation and five-minute demo. The final build baseline is Go 1.27.4. Dates, environment and measured results are in [verification](docs/verification.md), with phase acceptance in [the plan](DEVELOPMENT_PLAN.md).

Compose passed on Linux ARM64 under Lima. An acknowledged TCP event replayed across a service restart and recreation of both service containers with the named PostgreSQL volume. The API returned the original transaction and TCP returned a duplicate ACK.

Phase 17 refined the React console into a compact institutional workstation with local IBM Plex and Source Serif 4 fonts, shared square geometry, a KPI strip, transaction tables with sticky headers, and a model comparison table. The production build, two Chromium smoke tests and Go race checks passed. The browser also verified widths of 360, 390 and 1440 px. Wide tables use horizontal scrolling on phones, and dense graph labels can overlap at fit zoom. See [console verification](docs/verification.md#institutional-workstation-verification).

Alert status is process-local and the platform assumes a single operator and synthetic data. See [security constraints](docs/security.md).

The private GitHub repository is configured as `origin`, with local `main` tracking `origin/main`. Direct Git fetch and push require GitHub authentication in the terminal. Hosted integration and evaluation results are available in the [main-branch CI history](https://github.com/smehuyatina/fraudgraph/actions/workflows/ci.yml?query=branch%3Amain).

The local console served HTTP 200 at `127.0.0.1:8080` on 2026-11-26 with 800 synthetic transactions and 127 active accounts.

The five-minute synthetic investigation walkthrough is in [the demo guide](docs/demo.md).
