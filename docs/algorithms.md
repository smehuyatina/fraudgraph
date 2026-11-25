# Deterministic algorithms and explainable risk

The graph contains one node per account and directed settled transaction edges. Account history includes every status. Rules index chronological edges and use the latest settled event timestamp as the end of the investigation window, which makes historical imports and seeded runs comparable. Evidence links at most 32 transaction IDs per finding. The collector returns at most 100 current findings per kind.

| Rule | What it evaluates |
| --- | --- |
| Circular flow | Bounded directed DFS validates strictly increasing timestamps, same currency and a closed route. Canonical rotation suppresses repeat cycles across the same ordered accounts. Defaults: 30 seconds, five edges, 24 candidates per hop and 100,000 candidate visits. |
| Rapid intermediary | Same-currency credits must arrive before the debits matched to them. Checks at least four funders and recipients, at least 70% matched amounts and comparison with the account's prior outgoing rate. Defaults: 10 seconds. |
| Repeated small payments | Counts events below the amount ceiling by account and currency in the current time window. Compares with the prior ten-window baseline. Defaults: 10 seconds, seven events and 20,000 minor units. |
| Velocity spike | Compares four seconds of outgoing count with the prior ten count buckets. Defaults require at least 14 events and three standard deviations above the mean with a variance floor. Evidence includes amounts by currency. |
| Dense ring | Runs strongly connected components on recent settled edges. Flags components with 4–32 members and at least 55% directed unique pair density. Defaults: 60 seconds. |

Graph Explorer reports degree centrality, PageRank with sink mass redistribution and communities found by deterministic label propagation over unique settled peers. These metrics guide exploration and are visible alongside account risk.

Risk is a capped weighted sum from 0 to 100. Cycle and ring share a graph group. Small payments and velocity share a frequency group. Only the strongest feature in each group contributes. Rapid intermediary, elevated failed attempts and prior non-overlapping indicators can contribute independently. The breakdown displays the weight, applied points, evidence references and reason for suppression or capping. Default bands are LOW 0–29, MEDIUM 30–59, HIGH 60–79 and CRITICAL 80–100.

These demonstration thresholds describe heuristic risk points. A case requires human review and corroboration. Routine marketplace payout timing, refunds or a concentrated legitimate payment community can show similar patterns. Dense graphs, late arrivals outside the window and the search budget can hide some patterns. Model evaluation is offline and separate from the risk calculation.
