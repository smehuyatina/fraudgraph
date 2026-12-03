# Significant decisions

- Adopt a single Go process so acknowledgment, deduplication and analytical state share a clear consistency boundary. Keep integrations optional to preserve a small local MVP.
- Require an explicit dataset capacity and backpressure. Retain IDs for the full active dataset so old retries remain idempotent.
- Use TCP for financial events and UDP for best-effort metrics. Run the simulator over the actual ingestion transport to exercise the same validation and acknowledgment path.
- Hold an advisory writer lease on the single PostgreSQL session used by the processor. Keep the in-memory graph reconstructable and fail writes on lease/session loss.
- Train and calibrate offline from chronological synthetic transaction history. Load measured evaluation as a report artifact so the risk pipeline does not require Python.
- Render investigation narratives from recorded facts. Bound Ollama to account-scoped tool selection and a checked report emphasis.
- Host IBM Plex Sans, IBM Plex Mono and Source Serif 4 with the frontend and retain their OFL 1.1 notices. Centralize the workstation typography, spacing, surface and geometry tokens in the existing stylesheet. Use tables for transaction records and side-by-side model comparison, with fixed-width numerals for comparable values.

- Dataset uploads and scan jobs use a private local store so the deterministic Go processor retains its existing live session and optional integrations. Elliptic2 Research Mode works with supplied bounded inputs, and the Chainabuse budget persists separately from public results.

- Elliptic2 inference uses a versioned admission check based on a matched, cluster-disjoint holdout. The API rejects weak, degenerate and pre-gate artifacts. The console and exported reports retain the model comparison and rejection reasons.
- The full-background Elliptic2 experiment keeps the population cohort and fold assignments fixed before scanning the archive. Raw incident coverage includes cross-fold edges. Model features exclude these edges, and the experiment publishes a local edge projection only after the full archive passes integrity checks.

- Treat compressed background prefixes as ordered observations. Estimate coverage before comparing features, drop cross-partition incident edges and keep prefix models in the offline evaluator until a targeted export can establish per-cluster completeness.
- Use Elliptic1's documented timesteps for chronological verification. Describe Elliptic2 v1 results as cluster-disjoint retrospective evaluations pending a documented timestamp column and bin order.
- Compare Elliptic2 ranking candidates at a predetermined review quota on a reserved cohort. Preserve prior training and calibration membership, exclude shared-cluster components from earlier offline cohorts, and bootstrap paired precision at the same quota.
- Store full Elliptic2 adjacency in two sorted binary files with in-memory sparse keys and bounded disk-backed pages. Verify the archive and exact row count before publishing the local directory.
- Expose the configured Elliptic2 disk index through read-only, loopback-only lookups. Keep source edge order deterministic by neighbor and transaction ID. Preserve unsigned IDs as decimal strings across the API and browser.
- Use a cluster-only fragment for a link from an Elliptic2 research result. The link opens outgoing edges from the active local index, whose source manifest appears in the lookup panel.
- Use the URL fragment as the source of truth for indexed cluster, direction and page. An edge source opens its outgoing neighborhood, and an edge target opens its incoming neighborhood. Keep older cluster-only links compatible with the outgoing first page.

- Pair each rule's recorded detector explanation with a conditional interpretation in the frontend. Keep the original evidence, transfer links and severity together in the alert detail. Graph viewport and selection transitions follow the operating system's reduced-motion setting.

## Final presentation workflow

Reuse the existing TCP import, generator and indexed lookup from Overview. Keep the research graph separate from the synthetic transaction store. Show TCP outcomes before the ACK write and record ACK write errors independently. Keep the agent's visible history limited to executed tools, source, outcome and bounded output.
