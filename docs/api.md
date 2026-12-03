# REST and WebSocket API

Base URL for development is `http://127.0.0.1:8080`. REST uses JSON except file imports. With an API token configured, send `Authorization: Bearer <token>`. Browser mutations require a matching origin. Collection endpoints return `{"items":[],"total":0,"offset":0,"limit":50}`. Use `limit=1…200` and a nonnegative `offset`. The graph endpoint has its own limit.

| Method and path | Parameters and response |
| --- | --- |
| GET `/healthz` | Process readiness. Does not require credentials. |
| GET `/api/v1/accounts` | Paginated account summaries, ordered by descending risk. Optional `q` searches account IDs. |
| GET `/api/v1/accounts/{id}` | `account`, `related_accounts`, `detections`, `incoming_minor_by_currency` and `outgoing_minor_by_currency`. |
| GET `/api/v1/accounts/{id}/transactions` | Paginated account history. Same filters as the transaction monitor. |
| GET `/api/v1/accounts/{id}/risk` | Heuristic `points`, risk `level` and contribution `features`, including suppressed contributions. |
| GET `/api/v1/transactions` | Paginated events. Optional `q` searches IDs, `status` filters settled/pending/failed and `sort` accepts time, risk or amount. Amount sort groups by currency. |
| GET `/api/v1/transactions/{id}` | One event, its current endpoint risk and linked alert IDs. |
| GET `/api/v1/graph` | `nodes`, `edges`, `total_accounts`, `revision` and `as_of`. Optional `account` focuses one hop. `since` and `until` are inclusive RFC3339 timestamps. `limit` bounds settled edges to 1–400. Evidence edges are prioritized. |
| GET `/api/v1/alerts` | Paginated current findings with severity and workflow status. Optional `status` filters open, investigating or resolved. |
| GET `/api/v1/alerts/{id}` | Collection envelope with one alert. |
| PATCH `/api/v1/alerts/{id}` | JSON `{"status":"investigating"}`. |
| GET `/api/v1/metrics` | Overview counts, settled volume by currency, event timeline and sampled throughput. |
| GET `/api/v1/network` | Listening status and port, TCP outcome counts and the latest 32 TCP events, UDP sequencing and telemetry, and local processing activity. |
| GET `/api/v1/evaluation` | Measured model report, or 404 when no artifact is loaded. |
| GET `/api/v1/simulation` | State, configuration and sent count. |
| POST `/api/v1/simulation/start` | JSON `{"accounts":128,"rate":20,"seed":42,"scenario":"mixed"}`. Optional fixed `start_at` RFC3339, at least 40 minutes before wall time. |
| POST `/api/v1/simulation/pause`, `/resume`, `/stop` | State changes, with no body. Pause can complete an already in-flight event. |
| POST `/api/v1/simulation/reset` | Stops the run and clears the active transaction dataset and alert statuses. |
| POST `/api/v1/simulation/import?format=json\|csv` | Raw JSON array or CSV payload. 1–1000 rows, up to 1 MiB. Validates the file before sending records over TCP. Reports ACKs per row. An interrupted import may commit a prefix. Retry with the original IDs and unchanged payload. |
| POST `/api/v1/investigations` | JSON `{"account_id":"AC-00001","question":"Review its risk","use_ai":false}`. Returns mode, account, evidence, summary, tool calls and limitations. Each tool entry includes its source and execution status. |
| WS `/api/v1/stream` | Same-origin server stream. Sends `{"type":"snapshot","revision":42,"network":{…}}` on connect and about once per second. Refetch REST views after a revision change. Offers subprotocol `fg.v1`. Browsers with a token also offer `fg.token.<base64url-encoded UTF-8 token>`. |

Transaction shape:

```json
{
  "id": "source-event-42",
  "sender": "AC-00001",
  "receiver": "AC-00002",
  "amount_minor": 92000,
  "currency": "USD",
  "timestamp": "2025-01-01T00:00:00Z",
  "type": "transfer",
  "source_country": "US",
  "destination_country": "US",
  "device_id": "DEV-00001",
  "status": "settled"
}
```

CSV columns use the same order shown in the object. Types are transfer, payment, payout and refund. Statuses are settled, pending and failed. Amounts are positive integers capped at one trillion minor units. IDs contain 1–64 ASCII alphanumeric, period, underscore or hyphen characters and start with an alphanumeric. Currency and country codes use three and two uppercase letters. Self transfers and unexpected fields are rejected.

Errors use `{"error":"message"}`, with 400 for invalid requests, 401 for missing credentials, 403 for invalid browser origin, 404 for unavailable records, 409 for a conflicting import or reset and 429 for admission limits. Retry HTTP 503 or TCP `retry` with unchanged transaction IDs. The API caps active WebSocket sessions at 32.
