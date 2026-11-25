# Significant decisions

- Adopt a single Go process so acknowledgment, deduplication and analytical state share a clear consistency boundary. Keep integrations optional to preserve a small local MVP.
- Require an explicit dataset capacity and backpressure. Retain IDs for the full active dataset so old retries remain idempotent.
- Use TCP for financial events and UDP for best-effort metrics. Run the simulator over the actual ingestion transport to exercise the same validation and acknowledgment path.
- Hold an advisory writer lease on the single PostgreSQL session used by the processor. Keep the in-memory graph reconstructable and fail writes on lease/session loss.
- Train and calibrate offline from chronological synthetic transaction history. Load measured evaluation as a report artifact so the risk pipeline does not require Python.
- Render investigation narratives from recorded facts. Bound Ollama to account-scoped tool selection and a checked report emphasis.
