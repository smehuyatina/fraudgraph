# Data Scanner

Start the console with `bash scripts/run-local.sh`. Open **Data Scanner** to add files, inspect the preview and select a compatible analysis. **Dataset Library** holds uploads and **Scan History** reopens persistent results. **Investigation Reports** lists completed scans. JSON exports omit Elliptic graph identifiers and membership records. Banking findings can also be downloaded as CSV. The browser print view can save the report as PDF.

| Profile | Input and scope |
| --- | --- |
| Quick Scan | CSV or CSV members of supported ZIP archives. Checks structure, counts data records and displays the actual processing stage and rate. |
| Banking | Map the eleven fields from the existing transaction schema. Amounts use integer minor units and timestamps use RFC 3339. Identical transaction IDs are deduplicated and conflicting rows are rejected. The existing account graph, rules and heuristic scoring run against the uploaded dataset independently of the live workspace. Optional label columns are ignored. |
| Elliptic1 Graph Scan | Supply the original classes, edge list and headerless feature CSVs. Transaction IDs and timesteps are preserved. Results include directed edge counts, weak components, in/out degree and a bounded interactive neighborhood. Source labels remain separate. |
| Elliptic1 Model Training / Inference | Training is explicit. The structural baseline uses within-timestep degrees. Timesteps 1–29 fit preprocessing and weights, 30–39 select the threshold, and 40–49 measure holdout performance. A completed run registers the artifact. Inference requires an explicit compatible model choice. |
| Elliptic2 Research Mode | Supply `connected_components.csv`, `nodes.csv` and either the official `edges.csv` or a filtered `background_edges.csv`. Select up to 32 components by seed or choose one ID. The scan induces subgraphs from provided edges and records any display truncation. The label comes from the source data. |
| Elliptic2 Model Training / Inference | Explicitly sample 64–512 groups per source class. Components linked by shared cluster IDs remain in the same partition. Training compares the two-feature baseline and a 12-feature structural model on the same cluster-disjoint split. Inference requires a passing v2 model with the same edge source and skips truncated groups. |
| Chainabuse | Enter an address or choose from an uploaded two-column `blockchain,address` CSV. Review the normalized address and request cost before approving. Each approval authorizes one page of public results for one address. |

The local runner uses `$XDG_DATA_HOME/fraudgraph/uploads` (or `$HOME/.local/share/fraudgraph/uploads`). Set `FG_DATASET_ROOT` to use a separate private directory. A Go launch without that variable keeps uploads disabled. Scanner storage requires a loopback HTTP listener and inherits the console API token and same-origin rules. This is a single-operator workspace.

| Environment variable | Default |
| --- | --- |
| `FG_DATASET_LIMIT_BYTES` | 1 GiB shared across completed and reserved uploads |
| `FG_DATASET_RESERVE_BYTES` | 256 MiB of disk space reserved |
| `FG_SCAN_WORKERS` | 1, configurable from 1 to 4 |
| `FG_ELLIPTIC2_INDEX` | Empty. Enable read-only lookup with the path to a built index directory outside the static web root. |
| `CHAINABUSE_API_KEY` | Empty. Configure it on the backend only. |
| `FG_CHAINABUSE_MONTHLY_BUDGET` | 10 local requests per UTC calendar month. Set the value to match your authorized plan and account for usage outside FraudGraph. |

Uploads are streamed in chunks of up to 4 MiB. Pause aborts the current request. Re-select the same original files in the same tab to resume from the server's committed byte offsets. Cancel a scan from its detail view. A queued scan is recoverable after restart. An interrupted running scan is marked failed and can be submitted again. The store admits one server process per data directory. Dataset files are private and archives are inspected in place. The bounded ZIP reader accepts at most 128 entries and 4 GiB of declared expansion, with a compression ratio cap of 500:1 per member.

JSON currently supports storage and bounded syntax preview. Parquet supports storage only. Quick Scan processes at most five million CSV rows and limits each row to 128 KiB and 256 columns. Banking processes up to 50,000 rows. Elliptic1 allows up to 300,000 transaction nodes and 500,000 edges, with up to 64 visible nodes. Elliptic2 Research Mode caps the supplied inputs to five million rows in total. The offline index below handles the full ZIP64 background edge archive. The model evaluation tab continues to display the existing synthetic benchmark. Scanner training results show metrics for the uploaded Elliptic1 data. Elliptic2 model metrics describe a stratified research sample. They do not estimate performance at the source class prevalence.

Chainabuse candidates are deduplicated before selection. Supported formats are legacy Bitcoin (Base58Check) and 20-byte hexadecimal EVM addresses for ETH, Base, Arbitrum, Polygon, Avalanche and BNB Smart Chain. Chainabuse applies its own provider-wide limit. FraudGraph records attempted requests before sending them, applies a cooldown for HTTP 429 and keeps reports in the active view pending approval of any report-retention workflow. Elliptic identifiers never enter the address screening flow. A provider report remains an allegation, and an empty result is inconclusive.

The Kaggle publisher metadata reported CC BY-NC-ND 4.0 for both releases and total sizes of 697,459,499 bytes for Elliptic1 and 88,245,802,509 bytes for Elliptic2 on 2026-11-26. The complete official Elliptic1 archive and the three complete official Elliptic2 labeled-subset files were verified in an isolated local scanner. Repository fixtures and browser checks are synthetic. [Elliptic1 listing](https://www.kaggle.com/datasets/ellipticco/elliptic-data-set) · [Elliptic2 listing](https://www.kaggle.com/datasets/ellipticco/elliptic2-data-set) · [Elliptic2 reference implementation](https://github.com/MITIBMxGraph/Elliptic2) · [Chainabuse Get Reports](https://docs.chainabuse.com/reference/reports-1)

## Elliptic2 research inference eligibility

The expanded model uses cluster count, directed edge density, source and sink fractions, relays, merges, splits, reciprocal edges, isolates, maximum incoming and outgoing edge shares, and undirected transitivity. Training and preprocessing remain separate from calibration and holdout. The candidate threshold is selected using calibration data with a minimum 20% recall and 20% specificity.

The holdout must include at least 20 examples per source class. It requires ROC-AUC of at least 0.60, no more than 0.02 degradation versus the matched baseline, PR-AUC at least 0.05 above the positive-class fraction, and at least 20% recall and specificity. These are local research criteria. Earlier artifacts remain readable in history and require retraining before inference. The API returns HTTP 422 with the reasons if a model is blocked. Full reports show both models' metrics on the same holdout.
## Local full-background Elliptic2 index

Build and query the optional Go index from the `backend` directory. Supply the verified ZIP containing `background_edges.csv` and a new output directory on a local disk.

```sh
go build -o /tmp/ellipticindex ./cmd/ellipticindex
/tmp/ellipticindex build --archive /path/to/background_edges.csv.zip --out /path/to/new-index
/tmp/ellipticindex lookup --index /path/to/new-index --cluster 12345 --direction outgoing --limit 100
```

Use `incoming` to query the reverse index. Set `--offset` to `next_offset` for the next page. Each page contains up to 1,024 edge records, and IDs are JSON strings to preserve their full unsigned 64-bit range. The build accepts the official 196,215,606 rows by default. Plan for approximately 19 GB of additional temporary and final index space, beyond the source ZIP. [Index verification](verification.md#elliptic2-disk-index-on-2026-11-27)

From the repository root, start the local console with the built index:

```sh
FG_ELLIPTIC2_INDEX=/path/to/new-index bash scripts/run-local.sh
```

Open **Data Scanner** or **Blockchain Intelligence** and enter a cluster ID in **Elliptic2 background graph**. Choose the direction and page through the matching edges 50 at a time. Select a source cluster to open its outgoing edges or a target cluster to open its incoming edges. The address bar retains the cluster, direction and page, so the result can be reopened or restored with the browser’s Back and Forward buttons. For example, `#blockchain-intelligence/12345?direction=incoming&offset=50` opens the second incoming page. Incoming rows keep the source and target in their original order.

`GET /api/v1/elliptic2/index` returns the index availability and source manifest when configured. `GET /api/v1/elliptic2/neighborhood?cluster=12345&direction=incoming&limit=50&offset=0` returns the direction, offset, edge rows and an optional `next_offset`. Pass that offset to read the next page for the same cluster and direction. Rows are ordered by neighbor and transaction ID, and source duplicates remain separate rows. An unknown cluster yields an empty page. Lookups require loopback HTTP and use the console's configured API token. The index serves read-only research lookups independently of uploaded datasets, scans and model inference. [Scanner lookup verification](verification.md#elliptic2-scanner-neighborhood-lookup-on-2026-11-27)

In an Elliptic2 scan result, click a graph node or use **Cluster in subgraph**, then select **Look up indexed edges**. The link opens **Blockchain Intelligence**, loads the first outgoing page for that cluster, and can be reopened or refreshed. The lookup panel shows the indexed `background_edges.csv` source, its row count, index format version and CSV CRC32. The scan report shows the edge file used for its sampled subgraph.

In **Graph Explorer**, choose **Elliptic2** to query the complete index by cluster. **Both directions** loads up to 50 incoming and 50 outgoing rows per page. With one direction selected, each page has up to 50 rows. Links from the graph and table open the selected cluster in Graph Explorer. Its URL records the dataset, cluster, direction and page.
