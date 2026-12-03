# FraudGraph presentation Q&A

1. **What problem does FraudGraph solve?** It helps an analyst trace an unusual pattern back to the exact transfers that triggered it.
2. **What is the client-server design?** A TCP client sends transfers to a Go server. The browser reads results over HTTP and receives live updates over a WebSocket.
3. **Why did you use TCP for transfers?** TCP provides an ordered byte stream and retransmits lost data. The application also needs a reply that states whether the transfer was accepted.
4. **Why use UDP as well?** Telemetry is sampled regularly. A missed sample can be tracked with sequence numbers, and newer measurements can still arrive.
5. **How do you separate TCP messages?** Each JSON message starts with a four-byte, big-endian length. The server reads exactly that many bytes and limits the body to 8,192 bytes.
6. **What is an application ACK?** It is a framed JSON reply containing the processing result. The statuses are accepted, duplicate, rejected and retry.
7. **What if the connection drops?** Reconnect and resend the same ID and payload. The server can recognize a previously accepted record even if the client missed the reply.
8. **Can an ID be reused with different data?** The processor rejects an ID that already belongs to a different payload.
9. **What does the server validate?** It checks the format, identifiers, positive amount, currency, timestamps, country codes, transaction type and status.
10. **Why Go?** Go provides networking and concurrency in its standard library. The service uses bounded processing with deadlines on socket operations.
11. **What is a transaction graph?** An account is a node, and each settled transfer contributes a directed edge from sender to receiver.
12. **How does the graph path feature work?** It searches for a shortest directed route in the loaded graph. The chronological option requires strictly increasing transfer times.
13. **Which rules detect risk?** Circular flow, rapid intermediary, repeated small payments, velocity spike and dense ring.
14. **How does the dense-ring rule work?** It finds groups whose accounts can reach one another. It checks what share of possible directed pairs have recent transfers.
15. **What does a risk score of 32 mean?** The application awarded 32 out of 100 heuristic points under its rules. The number expresses rule contributions and helps prioritize review.
16. **Can a legitimate payment trigger an alert?** Yes. Refunds, routine forwarding or payout batches can create similar patterns. An analyst checks the purpose and evidence.
17. **What makes the AI component agentic?** The local model chooses from approved tools. The Go backend runs the selected account queries and uses the returned evidence for the report.
18. **What can a tool read?** The selected account's profile, risk score, recent transfers, linked accounts, graph summary and detection evidence are available within fixed bounds.
19. **What is Ollama and where does the data go?** Ollama runs the model on the local machine. The app sends the question and selected evidence to a loopback endpoint.
20. **What happens if Ollama fails?** The app returns the rule-based report. Agent activity identifies any completed model calls and the report's own evidence reads.
21. **Does FraudGraph require PostgreSQL?** The default runs in memory. Optional PostgreSQL commits accepted transactions and restores them after restart. Alert workflow status is process-local.
22. **Which data is real?** The live demo uses synthetic transfers. The public Elliptic1 and Elliptic2 research datasets come from Bitcoin activity.
23. **What did the Elliptic1 evaluation find?** On the later labeled test period, precision was 9.45%, recall 30.97% and F1 14.49%. The model found 197 of the 636 illicit labels.
24. **Did the Elliptic2 neighbor model improve the result?** Both methods found 17 suspicious groups at 800 reviews. Uniform random selection would find about 18.15 on average. The neighbor model missed the predeclared acceptance criterion.
25. **How fast is the index and what limits the system?** The 9.42 GB index reached 0.476 ms at p95 for an in-process 32-row first-page lookup on an Apple M4. Full API and browser time includes more work. The prototype runs with bounded local workloads and needs broader validation before operational use.
