# Five-minute Computer Networks demo

## Before class

Build once, then run the service from the project root.

```sh
(cd frontend && npm ci && npm run build)
bash scripts/run-local.sh
```

Open http://127.0.0.1:8080/#overview. Use an isolated demo instance with the in-memory transaction store. If the default ports are occupied, set `FG_HTTP_ADDR`, `FG_TCP_ADDR` and `FG_UDP_ADDR` to unused loopback addresses. Use the same address values in the terminal that runs the demo client.

To include optional features, start Ollama locally with an installed tool-capable model and set the model name before launching FraudGraph. If a complete Elliptic2 index is available, set its local directory as well.

```sh
FG_OLLAMA_MODEL=qwen2.5:1.5b FG_ELLIPTIC2_INDEX=/absolute/path/to/index bash scripts/run-local.sh
```

Preflight both optional features. With no Ollama, the account page returns a rule-based report. With no index, use the recorded lookup screenshot and published benchmark during the talk. The TCP, graph and export steps run without either optional service. Keep the browser on the new instance for the three-transfer demo. Loading 800 fixture transfers or starting the live generator from Overview is a separate demonstration option.

## Walkthrough

| Time | On screen | Say |
| --- | --- | --- |
| 0:00–0:45 | Open **Network monitor**. Run `python3 scripts/network-demo.py --cycle --tcp-only`. | “The client sends three synthetic transfers. The server reads each frame and sends an application reply.” |
| 0:45–1:10 | Compare terminal replies with the monitor. Open one accepted transfer. | “The server accepted three records. The repeat after reconnect was a duplicate, and the zero amount was rejected.” |
| 1:10–1:50 | Open **Alerts center**, expand the circular flow and show the threshold, risk points and three transfer links. | “This route returns to the first account within the configured time window. It is a reason to review the transfers.” |
| 1:50–2:35 | Open **Graph Explorer**. Trace from `NET-DEMO-A` to `NET-DEMO-C` in strict chronological order and open one transfer. | “The arrows show who sent each transfer. The timestamps give their order.” |
| 2:35–3:30 | Open `NET-DEMO-A`, select **Use local AI** and ask “Read the risk score and detection evidence. Explain the circular flow.” Open **Agent activity**. | “The model selects tools. The Go app runs them against this account and uses the returned facts to compose the report.” |
| 3:30–4:15 | In **Graph Explorer**, click **Elliptic2**. Show the first incoming and outgoing results for cluster `23650`. | “This is a lookup in public Bitcoin research data. The synthetic transfers are still in the demo workspace.” |
| 4:15–4:50 | Return to Graph Explorer and export the path as JSON or CSV. | “The file records the selected path, timestamps and graph scope.” |

## Wireshark demonstration

For an isolated synthetic session without a TCP token, capture on **lo0** (macOS) or **lo** (Linux). The capture filter is `tcp port 9090` and the display filter is `tcp.port == 9090`. Change the port in both filters when using a custom listener. If capture permissions are unavailable, open the prepared `FraudGraph TCP Demo.pcap` from the presentation folder. It records the same synthetic client on isolated Linux loopback on port 19134.

1. Start the capture and run `python3 scripts/network-demo.py --cycle --tcp-only`.
2. Inspect the handshake and use **Follow → TCP Stream**. Switch to **Hex Dump** to see the four-byte big-endian JSON length before each payload.
3. Find one JSON reply with `"status":"accepted"`. Explain that TCP packet ACKs confirm transport delivery, while this framed reply reports the server's decision.
4. Change streams to see the reconnect and the duplicate and rejected replies. With `--cycle` and no `--tcp-only`, the script also shows a UDP sequence gap and late-arrival recovery. That extra capture uses UDP 9091.

## What to check before presenting

- [ ] Overview can load the fixed fixture or start and stop the live generator.
- [ ] The TCP demo receives three accepted replies, one duplicate and one rejection.
- [ ] Recent TCP events link to stored transfer details.
- [ ] The circular-flow alert shows its threshold and points.
- [ ] The chronological path contains two transfers and exports as JSON or CSV.
- [ ] Ollama shows model-selected calls, or rule-based mode clearly appears.
- [ ] The Elliptic2 index opens from Overview, or its recorded screenshot is ready.
