# FraudGraph project state

The required MVP and all 16 implementation phases are complete. The Go service, native TCP/UDP, simulation and import, graph rules, explainable risk, React browser console and WebSocket passed native ARM64 verification. PostgreSQL replay passed on a disposable 17.9 server. The synthetic ML report is generated and visible in the console. The read-only agent passed end-to-end API and Chromium checks with local Ollama and `qwen3:1.7b`. Stopping the temporary daemon verified deterministic fallback.

The repository includes the Compose configuration, GitHub Actions workflow, fixture dataset, project documentation and five-minute demo. The final build baseline is Go 1.27.4. Dates, environment and measured results are in [verification](docs/verification.md), with phase acceptance in [the plan](DEVELOPMENT_PLAN.md).

Compose passed on Linux ARM64 under Lima. An acknowledged TCP event replayed across a service restart and recreation of both service containers with the named PostgreSQL volume. The API returned the original transaction and TCP returned a duplicate ACK.

Open verification: observe the GitHub Actions workflow on a remote repository. This checkout currently has no Git remote. Alert status is process-local and the platform assumes a single operator and synthetic data. See [security constraints](docs/security.md).

Next recommended task: run the CI workflow on the intended GitHub repository once a remote is configured (MEDIUM).
