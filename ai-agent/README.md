# Optional local investigations

The agent lives in Go at `backend/internal/investigation`. Set `FG_OLLAMA_MODEL` to a locally installed tool-capable model and run the Go service on the same host as Ollama. The default endpoint is `http://127.0.0.1:11434`. Start Ollama with `OLLAMA_NO_CLOUD=1` to enforce offline operation in the daemon as well. The UI opts in per report. The deterministic report works with the agent disabled, busy or unavailable.

Ollama selects read-only tools scoped to the requested account and a report emphasis. The server renders the report from actual records, selected evidence and fixed language for uncertainty. Agent activity shows model-selected tool calls and their execution status. Rule-based report reads carry their own label. The model can request up to two unused tools after its initial selection. The backend limits the entire attempt to 42 seconds and returns the rule-based report if the request fails. The first model prompt receives the question and tool definitions. The server selects the account before binding the tools, and calls with arguments are rejected. Unknown tools and unsupported final output are rejected. The HTTP client uses a loopback origin, disables redirects and checks for locally installed weights. Containerized deployments require a separate design for local Ollama connectivity.


## Verified model

`qwen3:1.7b` passed the assisted report and browser checks using Ollama 0.40.16 on Apple M4. With an offline-configured daemon running at the default address, pull the model and start the built console:

```sh
ollama pull qwen3:1.7b
FG_OLLAMA_MODEL=qwen3:1.7b ./scripts/run-local.sh
```

Load the demo dataset, open account `AC-00001`, select **Use local AI**, and ask “Use the get_risk_score tool to review this account’s risk.” Expand the returned tool call to see the recorded evidence.
