# Verification on 2026-11-25

Native environment: macOS ARM64, Apple M4, 10 logical cores, 24 GiB RAM, Go 1.27.4, official Node 24.22.3, Chromium via Playwright 1.65.1, Python 3.13.15 and disposable PostgreSQL 17.9.

| Check | Observed result |
| --- | --- |
| `go vet ./...` and `go test -race -count=1 ./...` | Passed. Covers malformed frames, duplicate ACK, UDP gaps, worker concurrency, API protection, graph algorithms, scoring, simulation and agent tool restrictions. |
| `FG_TEST_DATABASE_URL=… go test -race -count=1 -v ./internal/storage` | Passed on native PostgreSQL. Covers exclusive writer lease, durable insert, restart replay, repeat and dataset reset. |
| `npm run build` and `npm test` | Built successfully and passed both Chromium smoke tests against the native Go server, including real WebSocket and TCP traffic. |
| `python -m unittest discover -s ml-engine` | Temporal leakage regression passed. FastAPI health and evaluation endpoints returned the generated model report. |
| Ollama | Passed with a local HTTP test double and real `qwen3:1.7b` on Apple M4. See live verification below. |
| `docker compose --profile persistence config -q` | Passed with local test tokens. The stack was also built and run under Docker Engine on Linux ARM64 (see below). |
| Network demonstration | TCP returned accepted and duplicate for the same ID. UDP sequence 1, 3, 2 created and recovered one gap. The live app then loaded 800 demo events. |
| Dependency checks | Patched govulncheck, npm audit and pip-audit reported no known vulnerabilities. |
| GitHub Actions | Both hosted jobs passed on 2026-11-26. See the CI follow-up below. |

## Benchmarks

Local medians of three runs. The processor benchmark submits directly to the bounded in-memory queue, with one producer and four workers. TCP uses 10 concurrent loopback clients, four workers and actual framed acknowledgements. Graph and detector benchmarks use seeded mixed synthetic data with 2,000 configured accounts. Detector timing excludes graph construction. Allocated bytes per operation measure heap allocation during each workload. PostgreSQL, browser, external network and model inference are outside these benchmarks.

| Workload | Median elapsed | Median throughput | Allocated bytes/op |
| --- | ---: | ---: | ---: |
| In-memory transaction | 2.355 µs/op | 424,564 tx/s | 1,252 |
| Concurrent loopback TCP | 11.159 µs/op | 89,616 tx/s | 5,015 |
| Graph, 1,000 events | 0.471 ms/op | — | 727,844 |
| Graph, 10,000 events | 3.240 ms/op | — | 3,999,192 |
| Graph, 50,000 events | 17.112 ms/op | — | 20,088,687 |
| Detections, 1,000 events | 1.227 ms/op | — | 569,977 |
| Detections, 10,000 events | 1.769 ms/op | — | 767,987 |
| Detections, 50,000 events | 2.285 ms/op | — | 805,817 |

```sh
cd backend
GOMAXPROCS=10 go test -run '^$' \
  -bench 'Benchmark(ProcessTransaction|ConcurrentTCP|GraphConstruction|Detections)$' \
  -benchmem -benchtime=250ms -count=3 ./internal/{processing,networking,detection}
```

Synthetic ML results and measured inference latency are in [model-evaluation.json](../datasets/model-evaluation.json).


## Docker Compose restart verification

On 2026-11-25, macOS ARM64 hosted a separate Linux ARM64 VM with Lima 2.3.0, Docker Engine 29.10.1 and Docker Compose 5.1.4. The application image built from the repository Dockerfile. The `postgres:17-bookworm` container reported PostgreSQL 17.12 (Debian 17.12-1.pgdg12+1). The test used a new Compose project and named volume, ephemeral credentials, and loopback host ports 18080 (HTTP), 19090 (TCP) and 19091 (UDP).

| Check | Observed result |
| --- | --- |
| Cold launch | PostgreSQL became healthy. Application health, frontend HTML and the bundled 160-event evaluation were available. An unauthenticated metrics request received HTTP 401. |
| TCP, API and PostgreSQL | TCP acknowledged one new synthetic event. The authenticated API returned its exact transaction fields and PostgreSQL contained one row. |
| Application restart | After `docker compose restart fraudgraph`, the same event was restored and resending it returned `duplicate`. |
| Recreate both containers | Stopped FraudGraph, then recreated PostgreSQL and FraudGraph in sequence. Both container IDs changed. With the original named volume, PostgreSQL still had one row, the API returned the original event and TCP replied `duplicate`. |
| UDP within Compose | Injected sequence 1, 3, 2 from the PostgreSQL container to FraudGraph. The missing counter rose by one, then recovered. The out-of-order counter rose by one. |

With the credentials and persistence profile configured as in the README, the lifecycle commands were:

```sh
docker compose --profile persistence up -d --wait postgres
docker compose build fraudgraph
docker compose up -d --no-build fraudgraph
# Submit a synthetic event over TCP and check it via the API.
docker compose restart fraudgraph
# Confirm replay and send the same event again.
docker compose stop fraudgraph
docker compose --profile persistence up -d --wait --force-recreate postgres
docker compose up -d --no-build --force-recreate fraudgraph
# Confirm replay and duplicate ACK again with the original volume.
```


## Live Ollama investigation verification

On 2026-11-25, tested with Ollama 0.40.16 and `qwen3:1.7b` on Apple M4 using Metal. The isolated daemon confirmed cloud features were disabled. The isolated FraudGraph process loaded the 800-event synthetic fixture. The earlier 14B model had timed out. The small model first selected the intended tool but also emitted an account argument, which the server rejected. Tool selection now receives the question, with no server-supplied account identifier, and the prompt requires an empty argument object. The server binds the tools to the account selected by the API.

| Check | Observed result |
| --- | --- |
| Assisted API report | `POST /api/v1/investigations` for `AC-00001` with `use_ai: true` returned `ollama_assisted` in 1.690 seconds in one local run. `get_risk_score` returned 32/100, matching `GET /api/v1/accounts/AC-00001/risk`. |
| Chromium | Selected **Use local AI**, generated a report, and expanded the risk tool output. The displayed points matched the API report. |
| Ollama unavailable | Stopped the isolated daemon and repeated the same request against the running Go server. It returned the deterministic report and fallback explanation in 0.002 seconds in one local run. |
| AI opt-out | Requested a report with `use_ai: false`. The API returned the deterministic report without a fallback notice. |
| Go checks | `go vet ./...` and `go test -race -count=1 ./...` passed. The suite verifies scope and output validation with a test double. |

The model was installed with `OLLAMA_HOST=127.0.0.1:11435 ollama pull qwen3:1.7b`. The instance used `FG_OLLAMA_MODEL=qwen3:1.7b` and `FG_OLLAMA_URL=http://127.0.0.1:11435`. For default loopback setup see [the agent guide](../ai-agent/README.md).

## Institutional workstation verification

On 2026-11-25, ran the production frontend on macOS 27.0.1 ARM64 with the native Go 1.27.4 service, Node 24.22.3, npm 11.19.1 and Chromium 159.0.8154.6 through Playwright 1.65.1.

| Command or check | Observed result |
| --- | --- |
| `npm run build` in `frontend/` | TypeScript and Vite build passed. Vite reported the Lucide module-level directive warnings. |
| `npm test` in `frontend/` | Both Chromium tests passed in 7.7 s against the built frontend and native Go service. Covered 800 synthetic events imported through TCP, WebSocket revisions, graph selection and zoom, deterministic investigation, alert status, telemetry, model evaluation and simulation controls. |
| `go vet ./...` and `go test -race -count=1 ./...` in `backend/` | Both passed on the standalone Go setup. |
| `FG_HTTP_ADDR=127.0.0.1:18480 FG_TCP_ADDR=127.0.0.1:19490 FG_UDP_ADDR=127.0.0.1:19491 ./scripts/run-local.sh` with a focused Playwright probe | Inspected eight views at 1440, 390 and 360 px, including empty and populated overview states. Measured 32 px transaction rows and verified sticky headers, right-aligned amounts, all three sort indicators, keyboard focus, square surfaces and 2 px chart tooltips. All five WOFF2 files loaded from the service. No outbound requests or page errors were observed in the desktop probe. |

The first responsive probe found clipped chart timestamps and temporary horizontal overflow at 360 px when resizing. The final build passed after adjusting the chart margins and clipping the plot container during resize. Tables retain internal horizontal scrolling on narrow screens. Large graph neighborhoods can still have overlapping labels at fit zoom.

The five unmodified WOFF2 files total 160,144 bytes. The three Sans weights came from IBM’s `@ibm/plex-sans@2.0.0`, Mono came from `@ibm/plex-mono@2.5.0`, and Source Serif 4 came from Adobe’s `4.005R` WOFF2 release. The bundled notices identify both licenses as SIL OFL 1.1. [IBM Plex](https://github.com/IBM/plex) · [Adobe Source Serif 4](https://github.com/adobe-fonts/source-serif/releases/tag/4.005R)


## GitHub CI follow-up

The private repository's browser upload created commit `4f2df22` on 2026-11-25 and skipped the workflow directory. The workflow was added on 2026-11-26 at `583d23d`. GitHub's Ubuntu runners completed `integration` in 2m11s and `evaluation` in 29s. Integration ran Go vet, Go race tests with PostgreSQL 17, the production frontend build and Chromium smoke tests. Evaluation ran the Python tests and generated the synthetic evaluation report. [GitHub Actions run](https://github.com/smehuyatina/fraudgraph/actions/runs/45825783809)

In an isolated copy on macOS ARM64, `actionlint` 1.7.12 accepted `.github/workflows/ci.yml`. Go vet and race tests with a disposable PostgreSQL instance passed, as did a clean npm install, the frontend build and two Playwright tests. Python's unit test and evaluation script also completed successfully.

On 2026-11-26, `git bundle verify` accepted the exported history. Local `HEAD` and `@{upstream}` both resolved to `583d23d` after the import. A before-and-after check matched SHA-256 digests and file modes for 84 working files. The non-interactive command `git ls-remote --exit-code origin refs/heads/main` failed because the terminal lacked GitHub credentials.

On macOS ARM64, `./scripts/run-local.sh` launched the console with empty `FG_DATABASE_URL` and loopback HTTP, TCP and UDP listeners on ports 8080, 9090 and 9091. After fixture import, `curl` verified HTTP 200 for the console, `{"status":"ok"}` from `/healthz`, and 800 transactions and 127 active accounts from `/api/v1/metrics`.
