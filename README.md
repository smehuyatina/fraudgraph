# FraudGraph

FraudGraph is a financial transaction monitoring and investigation console for synthetic data. A Go service ingests acknowledged events over TCP, tracks best-effort UDP telemetry and runs five deterministic graph and behavior rules. The React interface shows the live transaction stream, directed account relationships, evidence and explainable risk points. PostgreSQL, offline model evaluation and local Ollama investigations are optional.

## Run locally

Requires Go **1.27.4 or later**, Node **24** with npm and macOS or Linux. Use the standalone Node ARM64 distribution on macOS.

```sh
(cd frontend && npm ci && npm run build)
bash scripts/run-local.sh
```

Open [the console](http://127.0.0.1:8080). In **Overview**, choose **Load demo data** for 800 reproducible synthetic events or **Start live simulation** to generate a live TCP stream. **Open Elliptic2 demo** opens a sample cluster lookup when the local index is configured. On a fresh start the in-memory dataset is empty.

Use **Data Scanner** to upload or resume a dataset and run compatible offline profiles. See [scanner setup and limits](docs/scanner.md).

For frontend development, start the Go service and run `npm run dev` in `frontend`. Vite listens on port 5173 and proxies the API and WebSocket to the Go service on 8080.

## Run with Docker Compose

Create local tokens. The command uses shell noclobber mode to preserve an existing `.env`.

```sh
(
  umask 077
  set -C
  {
    printf 'FG_API_TOKEN=%s\n' "$(openssl rand -hex 32)"
    printf 'FG_TCP_TOKEN=%s\n' "$(openssl rand -hex 32)"
    printf 'FG_POSTGRES_PASSWORD=%s\n' "$(openssl rand -hex 32)"
  } > .env
)
docker compose up --build
```

Open the console and paste the value of `FG_API_TOKEN` into the key icon's **API access** form. The TCP and UDP endpoints are published on host loopback on ports 9090 and 9091.

To enable PostgreSQL, start it first, then launch the Go service with the database URL. Use the application database exclusively for FraudGraph.

```sh
(
  set -a
  . ./.env
  set +a
  export FG_DATABASE_URL="postgresql://fraudgraph:${FG_POSTGRES_PASSWORD}@postgres:5432/fraudgraph?sslmode=disable"
  docker compose --profile persistence up -d --wait postgres
  docker compose up --build fraudgraph
)
```

With a native PostgreSQL install, pass a dedicated database URL via `FG_DATABASE_URL` when launching `scripts/run-local.sh`. The server initializes its table, commits before acknowledging and replays it on restart. **Reset dataset** clears the active dataset, including persistent transactions.

## Configuration

| Environment variable | Default or behavior |
| --- | --- |
| `FG_HTTP_ADDR` | `127.0.0.1:8080` |
| `FG_TCP_ADDR`, `FG_UDP_ADDR` | `127.0.0.1:9090`, `127.0.0.1:9091` |
| `FG_API_TOKEN`, `FG_TCP_TOKEN` | Optional on loopback. Non-loopback HTTP and TCP listeners each require their configured token of 24–256 bytes. |
| `FG_ELLIPTIC2_INDEX` | Optional directory of a built Elliptic2 background index. See the [scanner guide](docs/scanner.md). |
| `FG_DATABASE_URL` | In-memory mode when absent |
| `FG_WEB_ROOT`, `FG_MODEL_REPORT` | Static frontend directory and offline report path. `scripts/run-local.sh` supplies both. |
| `FG_DETECTION_CONFIG`, `FG_RISK_CONFIG` | Validated JSON overrides, loaded at startup |
| `FG_OLLAMA_MODEL`, `FG_OLLAMA_URL` | Model omitted by default. Endpoint defaults to `http://127.0.0.1:11434`. See [AI configuration](ai-agent/README.md). |

Example threshold and weight overrides:

```sh
export FG_RISK_CONFIG='{"medium":30,"high":60,"critical":80,"weights":{"circular_flow":28}}'
export FG_DETECTION_CONFIG='{"cycle_seconds":30,"cycle_depth":5,"small_payment_count":7}'
```

## Evaluate models and verify

```sh
python3 -m venv .venv
. .venv/bin/activate
pip install -r ml-engine/requirements.txt
python -m unittest discover -s ml-engine
python ml-engine/evaluate.py
(cd ml-engine && uvicorn app:app --host 127.0.0.1 --port 8081)
```

The generated report is displayed in **Model evaluation** on the next Go startup. Python exposes the same artifact at `GET /evaluation`. Recreate the paired dataset with `(cd backend && go run ./cmd/dataset)`. `datasets/demo-labels.csv` belongs in offline evaluation only.

```sh
(cd backend && go vet ./... && go test -race ./...)
(cd frontend && npm run build && npx playwright install chromium && npm test)
```

For the PostgreSQL test, set `FG_TEST_DATABASE_URL` to a disposable database before running the Go suite. The test clears that database's FraudGraph transaction table.

## Documentation

- [Architecture](ARCHITECTURE.md) and [technical decisions](DECISIONS.md)
- [REST and WebSocket API](docs/api.md) and [TCP/UDP protocol](docs/networking.md)
- [Deterministic algorithms and risk](docs/algorithms.md)
- [Test results and measured benchmarks](docs/verification.md)
- [Security review and deployment constraints](docs/security.md)
- [Five-minute demonstration and presentation outline](docs/demo.md)
- [Development plan and future work](DEVELOPMENT_PLAN.md)
