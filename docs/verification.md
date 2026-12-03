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

## Dataset Scanner verification on 2026-11-26

macOS ARM64 on Apple M4. The Go package suite passed with `go vet ./...` and `go test -race -count=1 ./...`. Linux ARM64 cross-build and the existing Python test passed. The production React build and all nine Chromium tests passed. They exercised upload, scan history, banking deduplication, graph canvases, PDF and file exports, the Chainabuse preview with the provider disabled, and explicit training and model selection for both Elliptic datasets. Local API tests verified authenticated WebSocket cancellation and mock provider behavior, including approval binding, durable quota and HTTP 429 cooldown.

A loopback API smoke test uploaded 10,280,017 synthetic bytes in three chunks and scanned exactly 40,000 records. It measured 0.06 s for upload and validation and 0.11 s for request to observed completion. This was a single run on an idle local instance.

The 153,218,318-byte official Elliptic1 ZIP passed upload and schema sampling. The graph scan observed 203,769 nodes, 234,355 edges and 49 timesteps. Source labels were 4,545 illicit, 42,019 licit and 157,205 unknown. The graph scan returned a 64-node neighborhood and completed in approximately 3.0 s as observed by the loopback client. The isolated training test used 26,381 training labels and 8,999 calibration labels. On the held-out timesteps, the threshold was 0.629637, precision 0.09453, recall 0.30975, F1 0.14485, PR-AUC 0.22184 and ROC-AUC 0.61781. The confusion matrix was 197 true positives, 1,887 false positives, 8,661 true negatives and 439 false negatives. Separate inference scored all transactions and flagged 30,718. Training and inference each completed in approximately 3.5 s as observed by the client. This is a structural research baseline. [Elliptic1 source](https://www.kaggle.com/datasets/ellipticco/elliptic-data-set)

The bounded official Elliptic2 ZIP prefixes contained 26,459 complete component rows, 8,093 membership rows and 506 background edge rows. A selected documented component reconstructed four clusters. No internal edge for that component appeared in the supplied edge prefix. Separate synthetic tests verify edge inclusion, exclusion, direction and seeded component selection. [Elliptic2 source](https://www.kaggle.com/datasets/ellipticco/elliptic2-data-set)

The three complete labeled Elliptic2 files were also verified through the scanner. It read 121,810 component labels, 444,521 membership records and 367,137 rows from `edges.csv`. With seed 42, all 32 sampled components had an internal edge, with 119 retained clusters and 93 directed edges. The source publication labels were 119,047 licit and 2,763 suspicious. Cluster-disjoint training with up to 256 examples per source class produced 290 training and 119 calibration labels. The 103-component held-out sample measured ROC-AUC 0.46644, PR-AUC 0.46444, precision 0.50485, recall 1 and F1 0.67097. The threshold returned 52 true positives, 51 false positives and no negative predictions. Separate inference scored and flagged all 32 selected components. These metrics are from a stratified sample. Full-background verification and live Chainabuse requests were outside this run.

## Elliptic2 matched quality verification on 2026-11-26

The same three complete labeled-subset files were read from local Kaggle archives. Both models shared the fixed seed-42 partition in each trial, grouping components that share cluster IDs. The original two-feature fit retained its unconstrained F1 calibration. The expanded model selected a threshold using the calibration class-rate constraints. Training and evaluation did not use Chainabuse or full-background archives. [Elliptic2 publication](https://arxiv.org/abs/2404.19109) · [Official dataset](https://www.kaggle.com/datasets/ellipticco/elliptic2-data-set)

| Sample per class | Holdout positive / negative | Features | ROC-AUC | PR-AUC | Recall | Specificity | F1 |
| ---: | ---: | --- | ---: | ---: | ---: | ---: | ---: |
| 256 | 52 / 51 | 2 | 0.46644 | 0.46444 | 1.0000 | 0.0000 | 0.67097 |
| 256 | 52 / 51 | 12 | 0.50490 | 0.50381 | 0.5000 | 0.5294 | 0.50980 |
| 512 | 94 / 111 | 2 | 0.53220 | 0.48301 | 1.0000 | 0.0000 | 0.62876 |
| 512 | 94 / 111 | 12 | 0.53920 | 0.50460 | 0.5000 | 0.5135 | 0.48205 |

The new confusion matrices were TP 26, FP 24, TN 27, FN 26 and TP 47, FP 54, TN 57, FN 47 respectively. Both candidates were blocked because ROC-AUC remained below 0.60 and PR-AUC lift fell below 0.05. The loopback API returned HTTP 422 when inference was requested with each candidate and with a version 1 artifact restored from the previous run. The report preserved the matched baseline and reasons. The two trials used stratified samples from the same source and are not independent external validations.

Unit tests covered feature counts, route eligibility and degenerate calibration. The production frontend build, all 10 Chromium scenarios, Go vet and race suite, Linux ARM64 build and existing Python test passed. Chromium verified both an approved synthetic model and a blocked model, including direct HTTP 422 when bypassing the disabled button.

## Elliptic2 bounded background context on 2026-11-26

Ran `ml-engine/evaluate_elliptic2_context.py` on macOS ARM64 with Python 3.13.15, NumPy 2.5.5 and scikit-learn 1.9.1. The labels, memberships and internal edges were the three complete official labeled files. The two background inputs were HTTP 206 byte ranges of the official `background_edges.csv` single-member ZIP. Verified that the smaller payload was an exact prefix of the larger one. The script records SHA-256 provenance, drops the incomplete trailing record and excludes background edges connecting different evaluation partitions. Raw inputs and per-cluster scores stay outside the repository. [Elliptic2 study](https://arxiv.org/abs/2404.19109) · [Official dataset](https://www.kaggle.com/datasets/ellipticco/elliptic2-data-set) · [Stratified group splitter](https://scikit-learn.org/stable/modules/generated/sklearn.model_selection.StratifiedGroupKFold.html)

The source labeled prevalence was 2.268%. Seed 42 assigns whole shared-cluster components to five stratified folds. Fold 0 is holdout, fold 1 is calibration, and folds 2–4 train the scaler and classifier. The comparison requires background observations for at least half of a subgraph's members and at least 20 examples per class in each partition. Both models use the same covered cohort, partitions and calibration rule.

| Population sample of 16,000 groups | Complete background rows | Observed selected clusters | Coverage-qualified suspicious holdout |
| --- | ---: | ---: | ---: |
| 256 MiB compressed prefix | 2,129,930 | 1,860 / 57,874 | 4 |
| 512 MiB compressed prefix | 4,242,156 | 3,439 / 57,874 | 6 |

The structural model on the 16,000-group population sample measured ROC-AUC 0.55828, PR-AUC 0.02749, precision 2.72% and recall 49.32%. Its holdout contained 73 suspicious labels among 3,200 examples. Neither prefix covered enough suspicious groups in that same population sample for a matched context comparison.

The 512 MiB coverage-first census found 8,110 groups with observations for at least half of their members, including 132 suspicious groups. A 5,819-group sample retained approximately the source class ratio. Its holdout contained 26 suspicious groups and 1,138 licit groups (2.23%). The reported context features describe observed edges in the ordered prefix.

| Matched model | ROC-AUC | PR-AUC | Precision | Recall | True / false positives |
| --- | ---: | ---: | ---: | ---: | ---: |
| 12 structural features | 0.46826 | 0.02350 | 2.34% | 19.23% | 5 / 209 |
| Structure plus six background-prefix measures | 0.43670 | 0.02365 | 1.44% | 7.69% | 2 / 137 |

The paired 1,000-draw cluster bootstrap for candidate-minus-structural ROC-AUC gave −0.03157 with a 95% interval of [−0.09862, +0.02800]. The experiment provided no clear benefit from the prefix features. The offline evaluation does not register models in the scanner. On the final 512 MiB runs, the population sample took 6.83 s and peaked at 184,598,528 resident bytes. The coverage-first run including bootstrap took 12.31 s and peaked at 296,337,408 resident bytes. Seven Python tests, Go vet, the Go race suite, and the scanner health check passed.

Reproduce with the existing Python environment. `--cohort population` selects the source-proportional cohort before measuring coverage. `--cohort covered` inventories coverage first.

```sh
OPENBLAS_NUM_THREADS=1 OMP_NUM_THREADS=1 python ml-engine/evaluate_elliptic2_context.py \
  --labels /path/to/connected_components.csv.zip \
  --nodes /path/to/nodes.csv.zip \
  --edges /path/to/edges.csv.zip \
  --background-prefix /path/to/background_edges.zip.prefix \
  --cohort covered --groups 16000 --seed 42
```

## Elliptic2 full background context on 2026-11-27

Official archive metadata confirmed a 24,478,974,927-byte ZIP with one DEFLATE member, 82,877,432,755 expanded bytes and member CRC32 `82282fb9`. The study reports 196,215,606 background edges. The evaluator streams the member without extracting the CSV. It accepts the source only after reaching a verified EOF and reading the exact published count. [Elliptic2 study, Table 1](https://arxiv.org/html/2404.19109v3) · [Official dataset](https://www.kaggle.com/datasets/ellipticco/elliptic2-data-set)

The structural reference was reproduced on macOS ARM64 with Python 3.13.15, NumPy 2.5.5 and scikit-learn 1.9.1. Seed 42 selects 16,000 labeled subgraphs with 57,874 distinct member clusters. The holdout contains 73 suspicious and 3,127 licit subgraphs. The SHA-256 for sorted memberships and fold assignments is `5d3a4c8a3d0ea6706d0be60a7868b6814f43b8ec5caf234e1058a28f4998d511`. Structural ROC-AUC was 0.55828 and PR-AUC was 0.02749.

Full-file coverage counts all matching endpoints, including those on edges between partitions. The comparison excludes those edges from its features and keeps every subgraph in the original cohort, including subgraphs with zero usable context. The optional local export preserves one row per matching source record with `clId1,clId2,txId`, in source order. The evaluator creates the final export only after integrity checks and records its SHA-256.

A 1,341,353,984-byte contiguous official range exercised the incident CSV projection with the frozen cohort. It supplied 10,567,955 complete source rows and 17,648 incident rows touching 7,491 of 57,874 selected clusters. This transport smoke check took 11.25 s at a maximum resident set of 168,050,688 bytes and made no completeness or model-quality claims.

An independent recount of the projected CSV reproduced the incident row and cluster totals for this prefix. A synthetic fixture verified that the recount handles self-loops, isolated clusters and cross-partition edges, and rejects unrelated edges. The full-run audit checks directional totals, the export hash, structural baseline reproducibility and consistency of the held-out confusion totals. A repeat run of the structural reference with the full evaluator's thread settings reproduced the original metrics and partition hash exactly.

Closing the MacBook lid suspended the official archive transfer. The live transfer resumed using completed byte ranges after wake. The local fallback was tested with a simulated interrupted range and rejected a mismatched ETag before recovering the missing bytes at the correct offset.

The local runner overlaps evaluation with transfer. It reads only completed byte ranges and uses a separately fetched ZIP footer for metadata. A synthetic ZIP test confirmed that decoding waits for a missing range. Full-run acceptance requires the assembled archive's footer to match and the streamed member to pass CRC and row-count checks before reconciliation. The independent recount then writes a local cluster coverage CSV with inbound and outbound counts, including zero-degree clusters, and records its SHA-256 in the audit.

A diagnostic on the first 11,676,942,336 contiguous compressed bytes read 93,126,511 complete rows in 91.35 s, with 188,039,168 bytes maximum resident memory. It counted 127,893 incident rows and reached 39,209 of 57,874 selected clusters. The unchanged partitions provided 2,357 holdout subgraphs with at least half their members observed, including 63 suspicious subgraphs.

| Matched model on the covered holdout | ROC-AUC | PR-AUC | Precision | Recall |
| --- | ---: | ---: | ---: | ---: |
| Structural | 0.55776 | 0.03241 | 3.28% | 49.21% |
| Structural plus prefix context | 0.54395 | 0.03211 | 2.73% | 80.95% |

The 1,000-draw paired cluster bootstrap gave a ROC-AUC difference of −0.01381 with a 95% interval of [−0.07256, +0.05044]. The larger prefix showed no clear discrimination gain. The comparison covers the qualifying subset of the original cohort and uses the ordered archive prefix.

The paper describes an edge timestamp feature. The released background CSV headers expose only `clId1,clId2,txId` and `feat#1` through `feat#95`. A temporal holdout needs a documented time field and bin ordering. [Elliptic2 study](https://arxiv.org/html/2404.19109v3)

```sh
OPENBLAS_NUM_THREADS=1 OMP_NUM_THREADS=1 python ml-engine/evaluate_elliptic2_context.py \
  --labels /path/to/connected_components.csv.zip \
  --nodes /path/to/nodes.csv.zip \
  --edges /path/to/edges.csv.zip \
  --background-archive /path/to/background_edges.csv.zip \
  --incident-edges /local/research/incident-edges.csv \
  --cohort population --groups 16000 --seed 42
```

Verification to date includes nine Python tests (`python -m unittest discover -v`), `go vet ./...` and `go test -race ./...` with Go 1.27.4, `npm run build` and all 10 scenarios in `npm test` with Node 24.22.3, plus the loopback scanner health check.

All 196,215,606 rows passed CRC and row-count checks. Found 252,472 incident rows, touching 57,874 of 57,874 selected clusters. ROC-AUC was 0.55828 for structure and 0.55072 with full context. Excluded 0 cross-partition rows from features. The export is 7,361,657 bytes with SHA-256 `5b52d77c7b2adacf52cf39fab48c513b136d06e41defe28af5cd074509dec309`. The independently reconciled coverage CSV has 57,874 data rows and SHA-256 `291fcc823ec90976b49af2725902cfdbb0dff9a4c7beb510fe3e021abc9b293d`.

| Matched model | ROC-AUC | PR-AUC | Precision | Recall |
| --- | ---: | ---: | ---: | ---: |
| Structural | 0.55828 | 0.02749 | 2.72% | 49.32% |
| Structural plus full background context | 0.55072 | 0.02699 | 2.54% | 68.49% |

At their separately calibrated thresholds, structure flagged 36 true positives and 1,286 false positives. Full context flagged 50 true positives and 1,920 false positives. Of the selected clusters, 56,776 had edges in both directions and 1,098 had incoming edges only.

The evaluation ran alongside the remaining transfer for 1,280.68 s, including waits for archive ranges, and peaked at 192,036,864 resident bytes. A separate check recomputed both CSV SHA-256 digests and counted 252,472 edge rows and 57,874 cluster rows after their headers.

The paired 1,000-draw cluster bootstrap gave a ROC-AUC difference of -0.00756 with a 95% interval of [-0.05099, +0.03466]. Verify the timestamp and bin mapping before running a chronological holdout with richer edge features.

## Elliptic temporal provenance audit on 2026-11-27

Elliptic2 v1 has no documented map from the public feature names to transaction timestamps or chronological bin order in the sources checked. The paper describes an edge timestamp feature and explains that most features were binned. Its reported benchmarks used random 80:10:10 partitions and omitted node and edge attributes. The public Kaggle metadata and the authors' guide and preprocessing code do not provide the timestamp mapping. [Elliptic2 paper, Sections 2.2.3 and 4](https://arxiv.org/html/2404.19109v3) · [Publisher's release](https://www.kaggle.com/datasets/ellipticco/elliptic2-data-set) · [Authors' preprocessing code](https://github.com/MITIBMxGraph/Elliptic2/blob/main/preprocess_glass.py)

Read the headers of all five released CSVs from their ZIP streams. `background_edges.csv` contains `clId1,clId2,txId` and `feat#1` through `feat#95`. `background_nodes.csv` contains `clId` and `feat#1` through `feat#43`. The labeled files expose only cluster IDs, component IDs, transaction IDs and labels. In the first 1,000,000 background records, adjacent `txId` values rose 585,871 times, fell 412,485 times and tied 1,643 times. The 252,472 incident records also showed increases and decreases. This tests whether file order sorts the identifiers. Establishing temporal order requires source documentation or an independently validated transaction-time field.

Elliptic1 served as the temporal control. The official archive contained 203,769 transactions across all 49 documented timesteps. Independently counted source class labels using the scanner's boundaries. [Elliptic1 paper, Section 2.1.3](https://arxiv.org/pdf/1908.02591)

| Elliptic1 split | Timesteps | Illicit | Licit | Unknown |
| --- | --- | ---: | ---: | ---: |
| Training | 1–29 | 2,871 | 23,510 | 94,423 |
| Calibration | 30–39 | 1,038 | 7,961 | 27,319 |
| Holdout | 40–49 | 636 | 10,548 | 35,463 |

On macOS ARM64 using Go 1.27.4, `go test -race -count=1 ./internal/datasets` passed. An isolated loopback server accepted the complete Elliptic1 ZIP in 4 MiB chunks, validated it and completed `POST /api/v1/scans` with profile `elliptic1_train`. The run reproduced ROC-AUC 0.61781, PR-AUC 0.22184 and the exact holdout confusion counts of 197 true positives, 1,887 false positives, 8,661 true negatives and 439 false negatives.

## Elliptic2 directed neighbor features on 2026-11-27

Reused the verified 252,472-row incident projection for the fixed 16,000-subgraph cohort. The evaluator verifies the projection SHA-256 and counts, the three labeled source hashes, the partition fingerprint and the original full-context baseline metrics. The candidate adds four group-level features. These are the log counts of distinct external inbound and outbound neighbors and the sum of squared edge shares per neighbor in each direction. Repeated edge rows contribute to concentration. Internal and cross-partition edges do not contribute to these four features.

| Model on the same 3,200 holdout subgraphs | ROC-AUC | PR-AUC | Precision | Recall | True / false positives |
| --- | ---: | ---: | ---: | ---: | ---: |
| Full-context baseline | 0.55072 | 0.02699 | 2.54% | 68.49% | 50 / 1,920 |
| Full context plus directed neighbor features | 0.58214 | 0.02978 | 2.81% | 30.14% | 22 / 761 |

The 1,000-draw paired cluster bootstrap gave a ROC-AUC difference of +0.03142 with a 95% interval of [−0.01501, +0.07941] and a PR-AUC difference of +0.00279 with an interval of [−0.00147, +0.01165]. The candidate flagged 1,159 fewer false positives and detected 28 fewer positives at its calibration-selected threshold. Both intervals include zero. This repeated holdout comparison is exploratory, and the candidate remains below the scanner's ROC-AUC and PR-AUC-lift acceptance thresholds.

```sh
OPENBLAS_NUM_THREADS=1 OMP_NUM_THREADS=1 python ml-engine/evaluate_elliptic2_neighbors.py \
  --labels /path/to/connected_components.csv.zip \
  --nodes /path/to/nodes.csv.zip \
  --edges /path/to/edges.csv.zip \
  --projection /local/research/incident-edges.csv \
  --full-report /local/research/full-report.json
```

The official projection run took 6.57 s and peaked at 212,598,784 resident bytes on macOS ARM64 with Python 3.13.15, NumPy 2.5.5 and scikit-learn 1.9.1. Ten Python tests, Go vet, Go race tests and the loopback scanner health probe passed. The tests cover repeated neighbors, direction, partition exclusion, zero coverage and altered bytes. A repeat neighbor run and a legacy 512 MiB prefix run reproduced their reports byte for byte.

## Elliptic2 fixed review budget on 2026-11-27

Kept the original 9,600 training and 3,200 calibration subgraphs. Reserved a fresh 3,200-subgraph holdout at source class prevalence with seed 43, excluding both earlier offline cohorts and components linked to them through shared clusters. The reserve contains 11,541 distinct clusters and 73 suspicious labels. The partition hash was fixed before background scanning and scoring. This tests generalization to new labeled clusters within the same data release.

Set the review quota in advance at one in 20 subgraphs. Each model ranks the same calibration or holdout pool, and a seeded hash breaks score ties independently of labels. The original projection reproduced both calibration results exactly. A new full-archive pass verified all 196,215,606 rows and CRC32 `82282fb9`. The combined training, calibration and test cohorts had 251,798 incident rows and complete coverage of all 57,990 selected clusters.

| Partition | Model | Reviewed | Suspicious found | Licit reviewed | Precision at budget | Recall at budget |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Calibration | Full context | 160 | 2 | 158 | 1.25% | 2.78% |
| Calibration | Full context plus neighbors | 160 | 3 | 157 | 1.88% | 4.17% |
| Holdout | Full context | 160 | 3 | 157 | 1.88% | 4.11% |
| Holdout | Full context plus neighbors | 160 | 7 | 153 | 4.38% | 9.59% |

The held-out precision difference was +2.50 percentage points. The paired cluster bootstrap repeated ranking at the same 5% quota on 1,000 draws and gave a 95% interval of [0.00, +4.38] percentage points. The observed improvement leaves substantial uncertainty and the candidate remains offline.

```sh
OPENBLAS_NUM_THREADS=1 OMP_NUM_THREADS=1 python ml-engine/evaluate_elliptic2_budget.py \
  --labels /path/to/connected_components.csv.zip \
  --nodes /path/to/nodes.csv.zip \
  --edges /path/to/edges.csv.zip \
  --background-archive /path/to/background_edges.csv.zip \
  --background-prefix /path/to/background-512m.zip.prefix \
  --prior-population /local/research/full-report.json \
  --prior-covered /local/research/covered-final.json
```

The run took 168.56 s and peaked at 317,980,672 resident bytes on macOS ARM64 with Python 3.13.15, NumPy 2.5.5 and scikit-learn 1.9.1. Twelve Python tests, Go vet and Go race tests passed. The earlier neighbor report reproduced byte for byte after sharing the scoring helper across evaluators. The loopback scanner health probe returned HTTP 200.

## Elliptic2 larger fixed-budget validation on 2026-11-27

Before scoring, fixed a 16,000-subgraph holdout with seed 44, a 5% review quota, and a working minimum precision gain of 1.00 percentage point. This means at least eight additional suspicious subgraphs per 800 reviews. The lower bound of the paired 95% interval must reach the minimum to confirm that gain. The threshold is a research criterion.

The evaluator reproduced the previous 3,200-subgraph reserve from its report, excluded it along with both earlier cohorts and their shared-cluster components, and used the original training and calibration groups. The new partition SHA-256 was fixed before the background scan at `88f550415068fc629aee4b238e70945551883e825a96d63f3f08a9e2a654b207`. Reproduce this validation by adding `--prior-budget /local/research/budget-report.json` to the preceding command.

The new holdout contained 363 suspicious subgraphs across 59,143 member clusters. Both models found 17 of the 363 at 800 reviews, with 783 licit subgraphs reviewed each. Precision was 2.125% and recall was 4.68% for both models. The paired 95% precision-difference interval was [−1.125, +1.50] percentage points. The candidate missed the predeclared working criterion and remains offline.

The full pass verified CRC and all 196,215,606 rows and reproduced the original calibration totals. It took 172.95 s, with 344,309,760 resident bytes at peak, on the same macOS ARM64 Python environment. Thirteen Python tests, Go vet and a fresh `go test -race -count=1 ./...` passed.

## Graph Explorer element inspector on 2026-11-27

The graph workspace uses a dark canvas, thin directed arcs and a violet selection highlight. Selecting an account emphasizes its local neighborhood and opens its account facts, risk contributions and transfers in the loaded view. Selecting a transfer isolates the actual edge and shows its ID, amount, timestamp, endpoints, type, status, currency, risk points and available country, device and alert data. Sender and receiver controls select those nodes without leaving the graph. Accessible account and transfer selectors provide an exact selection path for dense parallel edges.

Force layout uses one representative edge per account pair. Individual transfers have bounded curve offsets and retain distinct selection IDs. The inspector scrolls independently on desktop and stacks below the canvas on narrow screens.

The production build and all 10 Chromium scenarios passed with Node 24.22.3 on macOS ARM64. The integration test followed an account's transfer list into a specific transfer, checked its API timestamp and detail URL, selected the receiver and verified clearing and keyboard selection. An additional loopback Chromium check clicked a node and edge on a live 130-transfer view at 1440 px and confirmed the same transfer inspector at 390 px without document overflow or client errors.

### Graph exploration history

The account inspector can focus the graph on the selected account while retaining the applied UTC range. Back and Forward restore the account focus, date range and exact selected account or transfer. The page retains up to 80 entries during the current visit. A new selection after going back starts a new branch.

The production build and all 10 Playwright scenarios passed. The integration test followed a transfer into its counterparty's neighborhood, restored the original transfer and applied range, and checked that branching discards forward history. A separate live Chromium check verified touch navigation at 390 px without horizontal overflow or client errors.

### Direct links to graph records

Copy graph link encodes the selected account or transfer, focus and applied UTC range in the URL fragment. It omits the page query and authentication data. The link opens the referenced view directly in a new tab, and a read-only link field supports manual copying when clipboard access is unavailable. A referenced record outside the current view offers its detail page.

`GET /api/v1/graph` accepts an optional `transaction` ID from a shared view. A matching settled transfer occupies one of the existing edge slots after the focus and date constraints are checked. The response includes both endpoints and lists the transfer once. A malformed ID returns HTTP 400.

The production build, 10 Playwright scenarios, Go vet and Go race checks passed. Browser coverage included clipboard copy, reopening a filtered link, a transfer outside the default 160-edge window, malformed date handling and the unavailable-record path. A separate loopback preview with 800 synthetic transfers verified the same transfer, account, UTC filter and clipboard fallback at 390 px.

### Directed paths between accounts

Graph Explorer uses breadth-first search over the displayed transfer records. It finds a path with the fewest directed transfers under the applied account and UTC filters. It uses the existing response order for equally short alternatives. Each highlighted edge retains its transaction ID and opens the corresponding inspector record. The search uses graph direction and hop count.

The production build and all 11 Playwright scenarios passed. The new scenario verified a two-step path, the one-step reverse path, the exact transfer inspector, a no-path result in a narrower graph and clearing the route. A live Chromium run on the 800-transfer loopback demo verified that `demo-0000601` and `demo-0000602` remained highlighted while 158 other transfers were dimmed. The route and inspector rendered at 390 px without horizontal overflow.

### Chronological paths between accounts

The path panel offers Direction only and Strict chronological order. The latter minimizes the number of directed transfers subject to strictly increasing timestamps. It keeps earlier arrivals that may enable another hop and uses the full RFC 3339 timestamp precision. The result displays the original time of every step.

The production build and all 12 Playwright scenarios passed. A synthetic fixture verified that a two-step directional path had to use a three-step alternative in chronological mode, preserved nanosecond differences, and rejected ties and reversed timestamps. A live touch check at 390 px traced transfers at 00:00:24 and 00:00:24.04 UTC, opened the exact second record and showed no horizontal overflow or client errors.

### Shareable transfer paths

Copy graph link now records the path endpoints and ordering mode along with the selected record and graph filters. Opening the link opens the path panel, recalculates the path in the current graph and fits the first restored path. Back and Forward also preserve the path request. A missing endpoint retains its requested ID and shows the no-path state.

The production build and all 12 Playwright scenarios passed. The chronological fixture verified restoration of both endpoints, both UTC limits, the mode and the selected step in a fresh tab. It also verified restoring a cleared path from history and handling an unavailable destination. A separate loopback Chromium check opened a saved two-step path directly at 390 px and verified both highlighted edges, the selected transfer and horizontal fit.

### Fixed path reports

Graph Explorer exports the resolved path as a versioned JSON report or a CSV with one row per transfer. Both record the graph revision and as-of time, scope, path mode, selected step and ordered transaction facts. Amounts remain integers in minor units and timestamps retain their source precision. Exports use the displayed result at the time of the click and are available when a path exists.

The production build and all 12 Playwright scenarios passed. The chronological fixture downloaded both formats, checked the graph revision, filters, ordered transaction IDs, amounts and nanosecond timestamps, then added a direct transfer. The graph recomputed a shorter route and the two downloaded files stayed byte-for-byte identical. A live Chromium touch check at 390 px downloaded and verified both reports from the 800-transfer loopback demo.

## Elliptic2 disk index on 2026-11-27

Built the local CLI with Go 1.27.4 on macOS ARM64, Apple M4 and 24 GiB RAM. `ellipticindex build --archive /path/to/background.zip --out /path/to/new-index` read all 196,215,606 rows from the 24,478,974,927-byte ZIP64 and verified CRC32 `82282fb9`. It streamed 82,877,432,755 CSV bytes and indexed both directions. Build wall time was 365.03 s, maximum resident memory was 62,668,800 bytes, stage size peaked at an observed 18,684,338,232 bytes, and the published index occupied 9,419,115,695 bytes of logical file size.

An in-process audit compared every incoming and outgoing record for all 57,874 reference clusters with the earlier verified 252,472-row incident projection. It checked 299,527 endpoint occurrences, 115,748 first pages and 1,415 additional pages using 32 rows per page. No differences were found. Index open took 5.34 ms. First-page lookup latency was 7.17 µs at p50, 475.88 µs at p95 and 641.75 µs at p99. The audit ran for 14.96 s in randomized cluster order with the OS file cache left as-is after building.

Go vet and `go test -race -count=1 ./...` passed. Focused tests covered pagination across sparse-directory blocks, exact duplicate rows, self-loops, 64-bit IDs, row count, CRC failure and protection of an existing index.

## Elliptic2 scanner neighborhood lookup on 2026-11-27

Verified on Apple M4 with macOS 27.0.1 ARM64, Go 1.27.4, Node 24.22.3 and Chromium 159.0.8154.6. The local preview used the existing 196,215,606-row index through `FG_ELLIPTIC2_INDEX` at `127.0.0.1:18082`. A paged API comparison against the earlier audited `incident-edges.csv` matched the exact order, transaction IDs and endpoints for cluster `23650`. The incoming lookup returned 174 rows over four pages and the outgoing lookup returned seven rows on one page. The browser showed the same page lengths, supported backward paging and keyboard focus on the scrollable result table, and handled an empty lookup and a 64-bit overflow. Checked Data Scanner at 1440 px and Blockchain Intelligence at 390 px.

Startup rejected a missing configured directory, a non-loopback HTTP listener and an index beneath the static root. The synthetic API regression test checked authentication, disabled-index behavior, pagination, original edge orientation, input bounds and exact unsigned IDs. The standalone Playwright suite ran with the index unset. The build emitted bundle warnings for lucide-react's module directives.

```sh
# backend/
go test -count=1 ./internal/api ./internal/ellipticindex -run 'Test(Elliptic2Neighborhood|LookupPaginationAcrossSparseSamples)'
go vet ./...
go test -race -count=1 ./...
preview=$(mktemp -d /tmp/fraudgraph-index-preview.XXXXXX)
go build -o "$preview/fraudgraph" ./cmd/fraudgraph

# frontend/
npm run build
npm test

# Preview with the verified full index
curl -fsS 'http://127.0.0.1:18082/api/v1/elliptic2/neighborhood?cluster=23650&direction=incoming&limit=50&offset=0'
```

All commands passed, including 12 Playwright tests. The next scanner phase will connect the Research Mode cluster selection to the indexed lookup and identify the source of the returned edges.

## Elliptic2 Research cluster links on 2026-11-27

Verified on Apple M4, macOS 27.0.1 ARM64, Go 1.27.4, Node 24.22.3 and Chromium 159.0.8154.6. A focused browser regression uploaded a synthetic subgraph containing cluster ID `18446744073709551615`. With the index unset on the test server, the report rendered and the destination showed the disabled state without an edge request. With a browser-scoped index response, both the initial lookup and the reload sent the exact 20-digit ID. The first run exposed an absolutely positioned scan canvas intercepting clicks. Constraining the canvas to the scan panel fixed the issue.

An additional Chromium smoke test ran against an isolated Go service with the existing full index and a temporary upload store. Selected cluster `23650` via the graph at 1440 px and via the selector at 390 px. Both views loaded seven outgoing edges, displayed the manifest CRC32 `82282fb9`, restored the same cluster on reload, switched to a 50-row incoming page and returned to the research report with browser Back.

```sh
# backend/
go vet ./...
go test -race -count=1 ./...

# frontend/
npm run build
npm test -- --grep 'opens a selected Elliptic2 cluster'
npm test
```

All commands passed, including the 12-test Playwright suite. The build retained its existing lucide-react module directive warnings. The next scanner phase will add navigation from indexed edge endpoints and include direction in lookup links.

## Elliptic2 indexed edge navigation on 2026-11-30

On macOS 27.0.1 ARM64 with Node 24.22.3 and Go 1.27.4, TypeScript and the Vite production build passed. The complete Playwright suite passed all 13 tests. The new test used synthetic edge rows and checked manual search, source and target links, keyboard activation with an exact 64-bit cluster ID, pagination, reload and Back. The older Research Mode link and disabled-index behavior also passed. The backend passed `go vet ./...` and `go test -race -count=1 ./...`. The Vite build emitted two dependency warnings about client directives in Lucide.

Chromium also exercised the running loopback service at port 18082 with the full 196,215,606-edge index at widths of 1440 and 390 px. The incoming result for cluster 23650 loaded 50 rows. Clicking the first source opened that cluster's outgoing neighborhood. Back restored the incoming first page. Next and reload restored offset 50 and rows 51–100. This phase used local verification.

## Scanner and Graph Explorer release candidate on 2026-11-30

Started from a fresh local clone of the GitHub baseline `d9dda5f` and applied 58 reviewed code and documentation files. The snapshot excluded the disk index, dataset archives, credentials, and generated build outputs. On macOS ARM64, npm 11.8.0 and Node 24.22.3 passed `npm ci`, `npm run build`, and all 13 Playwright tests. Python 3.13 installed the requirements in an isolated environment, passed all 13 unit tests, and generated a synthetic evaluation report outside the checkout. Go 1.27.4 passed `go vet ./...` and `go test -race -count=1 ./...`, including storage integration against a disposable loopback-bound PostgreSQL 17.12 container under Docker Engine 29.4.3.

Uploaded the candidate to the existing private repository on `codex/scanner-graph-release`. GitHub confirmed one commit, `5193e1f`, and 58 changed files. The [push run](https://github.com/smehuyatina/fraudgraph/actions/runs/46376270322) and [pull-request run](https://github.com/smehuyatina/fraudgraph/actions/runs/46376628407) each passed `integration` and `evaluation`. [PR #2](https://github.com/smehuyatina/fraudgraph/pull/2) remains a draft.

## Graph motion and alert explanations on 2026-12-02

On macOS ARM64 with Node 24.22.3 and Go 1.27.4, TypeScript and the Vite production build passed, along with all 14 Playwright tests, `go vet ./...` and `go test -race -count=1 ./...`. Browser coverage checked all five known detector types and an unknown-type fallback with a mocked response. The full-stack test used the synthetic import and verified the recorded risk explanation, potential impact, alert status change, graph canvas background and reduced-motion styles. The Vite build emitted existing Lucide client-directive warnings.

Chromium verified the running loopback demo at port 18082 at 1440 px and 390 px. The browser exercised graph zoom and fit, transfer selection, live alert expansion and the reduced-motion setting. Captured both views at both widths for visual review. No page errors, graph transition warnings or horizontal overflow were observed in those checks. This phase used local verification.

The follow-up review compared the complete working tree with the previous release snapshot and isolated five frontend and test files plus four project records. A fresh npm install, the production build, all 14 Playwright tests, Go vet and Go race tests passed in the isolated clone. The nine files were uploaded in directory-specific commits to draft PR #2. At the final commit `144c410`, [push CI](https://github.com/smehuyatina/fraudgraph/actions/runs/46802098715) and [pull-request CI](https://github.com/smehuyatina/fraudgraph/actions/runs/46802104605) each passed integration and evaluation.

## Final release review on 2026-12-02

Verified the source archive downloaded through GitHub for `codex/scanner-graph-release` at `144c410`. All 123 Git blob hashes matched `codex/graph-motion-review` with no extra files. The executable bit on `scripts/run-local.sh` differed in the archive. The documented `bash scripts/run-local.sh` invocation succeeded with an isolated XDG directory. The console, health endpoint, empty scanner library, private `0700` upload directory and optional-index fallback passed on loopback.

With Node 24.22.3, npm 11.8.0 and Go 1.27.4 on macOS ARM64, the published source passed `npm ci`, `npm run build`, all 14 Playwright tests, `go vet ./...` and `go test -race -count=1 ./...`. GitHub showed all four hosted checks passed with no base conflicts. Marked [PR #2](https://github.com/smehuyatina/fraudgraph/pull/2) ready for review.

## Computer Networks presentation polish on 2026-12-02

macOS ARM64, Apple M4, Go 1.27.4, Node 24.22.3, Playwright Chromium and Python 3.13.15. A fresh loopback launcher used HTTP 18125, TCP 19126 and UDP 19127 with an isolated scan directory and in-memory transactions. `python3 scripts/network-demo.py --cycle --tcp-only` produced three accepted replies, one duplicate on reconnect and one rejection for a zero amount. The server exposed its bound port and the exact outcome counts. The detector found the three-transfer loop, with a two-second elapsed time and 32 points. The dashboard stored three transfers. Chromium traced two of these transfers in chronological order and downloaded the path JSON.

Ollama 0.40.19 with local `qwen2.5:1.5b` selected `get_risk_score` and `get_detection_evidence`. Both completed and the report used the account's recorded 32 points. One observed loopback request took 2.30 s. Chromium checked the Agent Activity panel with real Ollama. The automated browser test checked fallback with model configuration omitted. Go tests covered the bounded additional-evidence round using a local HTTP test double, including repeats and too many requests.

The Elliptic2 Overview link opened 50 incoming rows for cluster 23650 at desktop and mobile sizes against the running indexed preview at port 18082. It reported 196,215,606 rows and source CRC32 `82282fb9`. The earlier process still has the index files open. Its old temporary directory lacks the manifest and cannot start a new indexed process. Earlier index build and latency figures are from the recorded benchmark above. This run exercised an indexed lookup through the UI.

Validation commands were `go vet ./...`, `go test -race -count=1 ./...`, `tsc --noEmit`, `vite build`, `playwright test` and `python -m unittest discover -s ml-engine`. The local Chromium suite passed 16 cases and Python passed 13. Vite emitted the existing Lucide module directive notices. The PostgreSQL test skipped without a disposable database URL. A TShark capture attempt on lo0 reported that opening the BPF device requires capture permissions. No hosted checks were run for this local polish.

## Monochrome console and graph pulse verification

TypeScript, the production Vite build and 17 Playwright Chromium scenarios passed. The loopback preview at 18082 rendered moving pulses on the selected account view. Chromium verified that the overlay clears when reduced motion is enabled, resumes when disabled and follows the resized canvas at 390 px. The desktop render at 1440 px showed separated nodes and legible inspector text. The source color check found no chromatic six-digit hexadecimal colors in the console.

## Indexed Elliptic2 graph

The new preview at port 18128 served the durable 196,215,606-row index. Chromium opened the neighborhood from Overview at 1440 px and 390 px, displayed the first 50 records, selected the grouped edge and retrieved transaction ID 619882. The first page consisted of 50 transfers from cluster 103186 to cluster 23650. Paging opened the next graph from offset 50. The TypeScript check and production build passed. The route test covers graph rendering, shared arrows for repeated endpoints and exact transaction IDs.

## Defense rehearsal on 2026-12-03

Started a fresh loopback instance with the durable Elliptic2 index and local Ollama. The Python client observed three accepted replies, one duplicate after reconnect and one rejection for a zero amount. Chromium opened the circular-flow evidence, traced two chronological transfers and downloaded JSON. Ollama selected risk and detection tools. Graph Explorer displayed 50 incoming and seven outgoing results for cluster 23650, then restored the second page after reload.

Go vet and the full Go race suite passed with a disposable PostgreSQL 17 container. `TestPostgresReplay` passed. A separate, network-isolated Linux ARM64 container captured 26 packets from the synthetic TCP client on loopback. TShark decoded three accepted application replies on the first stream and duplicate and rejected replies on the second stream. Native macOS capture remains permission-limited. The presentation copy uses screenshots from the fresh instance.
