# FraudGraph development instructions

- Keep the deterministic Go pipeline independently runnable. PostgreSQL, Python evaluation and Ollama are optional runtime integrations.
- Work through DEVELOPMENT_PLAN.md. Announce objective, recommended reasoning effort and rationale, files, dependencies, expected outcome and acceptance criteria before each phase. Run checks and record actual results, decisions and outstanding issues with a next-phase recommendation.
- Preserve deterministic replay, transaction ID idempotency, bounded workloads, integer minor currency amounts and explicit socket deadlines. Validate at transaction entry points.
- Keep synthetic labels outside ingestion and feature engineering. Use findings as evidence-backed risk indicators. Scores are configurable heuristic points.
- Default to loopback listeners. Keep credentials in environment variables and confine AI to bounded, read-only account tools. Never add real financial or personal data to fixtures.
- Keep the app runnable and run focused tests, race checks and cross-component smoke tests before declaring verification. Record the environment and commands alongside measured results.

## Execution protocol

- Start with AGENTS.md and PROJECT_STATE.md, then inspect relevant symbols only. Read large files incrementally and skip generated artifacts.
- Before substantial work, use a header under 80 words covering task, minimum sufficient effort and rationale, actual agent count and roles, scope and token strategy. Include dependencies and acceptance criteria for phase work.
- Use one agent by default. When independent, authorized delegation reduces work, assign isolated file ownership, precise interfaces and a stopping condition. Avoid overlapping changes and recursive delegation.
- Progress from targeted tests to package checks, integration, and release verification. After two failed attempts, reassess the evidence. After three unsuccessful attempts, report the blocker.
- On completion, report status, effort, actual agents, changed paths, actual tests and issues, and the next task and effort. Report token usage only when measured.
- Keep PROJECT_STATE.md current, record phase results in DEVELOPMENT_PLAN.md, update ARCHITECTURE.md for material changes and log significant decisions in DECISIONS.md.
- Stabilize the required MVP through end-to-end testing before implementing persistence, ML or AI. Keep distributed infrastructure, Neo4j and advanced authentication out of the MVP.
