# Five-minute demonstration

Before presenting, build and start the console following the README. Keep a browser at Overview and a terminal at the repository root. Start with a fresh demo instance. If demonstrating the Compose configuration, authenticate with the local API token and export the two demo tokens in the terminal.

| Time | Show | Narration |
| --- | --- | --- |
| 0:00–0:40 | Open **Simulation**, choose **Load demo data**, then **Overview**. | “These 800 transactions are synthetic. The dashboard summarizes settled volume, the account risk distribution and current evidence.” |
| 0:40–1:30 | Open **Alerts center**, expand a circular-flow finding, inspect its transaction IDs and set the status to investigating. | “This alert is a directed route whose transfers arrived in temporal order. The record shows the chain and the reason for review.” |
| 1:30–2:25 | Focus `AC-00001` in **Graph explorer**. Select a node or edge, enable community outlines and follow an account link. | “I can trace direction, inspect amounts and see which records support a finding.” |
| 2:25–3:05 | Open account risk breakdown and generate a deterministic report. | “The breakdown shows which signals contributed and which were grouped. The report includes the observed evidence and plausible legitimate explanations.” |
| 3:05–4:10 | Open **Network monitor**, run `python3 scripts/network-demo.py` and refresh the view if needed. | “TCP acknowledged one accepted transaction and one duplicate. UDP saw a missing sequence and recovered it when the delayed packet arrived.” |
| 4:10–4:45 | Start the mixed simulator, let the browser update and pause it. | “Both the live generator and the import exercise the same TCP ingestion path. WebSocket revisions update the console.” |
| 4:45–5:00 | Open **Model evaluation**. | “The metrics come from a chronological synthetic holdout. This evaluates the demo models under measured conditions.” |

## Hackathon presentation outline

1. **Problem** — transaction monitoring needs explainable evidence and an investigation workflow.
2. **Architecture** — TCP/UDP, bounded Go processing, directed graph, risk scores and live browser.
3. **Detection** — show one circular route and its exact transaction evidence. Summarize the other four rules.
4. **Investigation** — drill into the account, risk contributions and report. Mention the optional local tool assistant.
5. **Verification** — present latency and throughput with conditions, then show synthetic model precision and recall.
6. **Next work** — calibrated detectors, dedicated deployment roles and TLS controls, durable alert workflow and large graph evaluation.
