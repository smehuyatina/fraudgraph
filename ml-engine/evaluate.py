"""Chronological transaction anomaly evaluation using only synthetic fixtures."""
import argparse
import csv
import hashlib
import json
from collections import defaultdict, deque
from datetime import datetime
from itertools import groupby
from math import log1p
from pathlib import Path
from time import perf_counter_ns

import networkx as nx
import numpy as np
from sklearn.ensemble import IsolationForest
from sklearn.metrics import auc, confusion_matrix, precision_recall_curve, precision_recall_fscore_support

FEATURES = (
    "log_amount_minor", "log_prior_mean_same_currency", "relative_amount_deviation",
    "outgoing_5s", "incoming_5s", "outgoing_incoming_ratio", "unique_counterparties",
    "directed_degree", "log_seconds_since_last_outgoing", "cross_border",
)


def features(records):
    """Build a feature row before applying any event with the same timestamp."""
    events = [(datetime.fromisoformat(tx["timestamp"]).timestamp(), tx) for tx in records]
    events.sort(key=lambda item: (item[0], item[1]["id"]))
    network = nx.DiGraph()
    history = defaultdict(lambda: [0, 0])
    outgoing, incoming = defaultdict(deque), defaultdict(deque)
    last = {}
    rows, identifiers, times, durations = [], [], [], []
    for at, stamped in groupby(events, key=lambda item: item[0]):
        group = [tx for _, tx in stamped]
        for tx in group:
            started = perf_counter_ns()
            sender, receiver = tx["sender"], tx["receiver"]
            amount = tx["amount_minor"]
            count, total = history[sender, tx["currency"]]
            previous_mean = total / count if count else 0.0
            previous_out, previous_in = outgoing[sender], incoming[sender]
            for queue in (previous_out, previous_in):
                while queue and queue[0] < at - 5:
                    queue.popleft()
            peers, degree = 0, 0
            if sender in network:
                peers = len(set(network.predecessors(sender)) | set(network.successors(sender)))
                degree = network.degree(sender)
            rows.append((
                log1p(amount), log1p(previous_mean), abs(amount - previous_mean) / (1 + previous_mean) if count else 0,
                len(previous_out), len(previous_in), len(previous_out) / (1 + len(previous_in)),
                peers, degree, log1p(at - last[sender]) if sender in last else 0,
                int(tx["source_country"] != tx["destination_country"]),
            ))
            identifiers.append(tx["id"])
            times.append(at)
            durations.append((perf_counter_ns() - started) / 1e6)
        for tx in group:
            if tx["status"] != "settled":
                continue
            sender, receiver = tx["sender"], tx["receiver"]
            aggregate = history[sender, tx["currency"]]
            aggregate[0] += 1
            aggregate[1] += tx["amount_minor"]
            outgoing[sender].append(at)
            incoming[receiver].append(at)
            last[sender] = at
            network.add_edge(sender, receiver)
    return np.asarray(rows), identifiers, np.asarray(times), np.asarray(durations)


def split_at(times, fraction):
    return int(np.searchsorted(times, times[int(len(times) * fraction)], side="left"))


def assess(name, predict, calibration, holdout, labels, feature_ms):
    # Calibrate a demonstration review budget without labels.
    cutoff = float(np.quantile(predict(calibration), 0.90))
    scores, elapsed = [], []
    for row in holdout:
        start = perf_counter_ns()
        scores.append(float(predict(row.reshape(1, -1))[0]))
        elapsed.append((perf_counter_ns() - start) / 1e6)
    scores = np.asarray(scores)
    flagged = scores >= cutoff
    p, r, f, _ = precision_recall_fscore_support(labels, flagged, average="binary", zero_division=0)
    matrix = confusion_matrix(labels, flagged, labels=[0, 1])
    tn, fp, _, _ = matrix.ravel()
    curve_p, curve_r, _ = precision_recall_curve(labels, scores)
    total_ms = feature_ms + np.asarray(elapsed)
    return {
        "name": name, "threshold": cutoff, "precision": p, "recall": r, "f1": f,
        "confusion_matrix": matrix.tolist(), "pr_auc": auc(curve_r, curve_p) if np.unique(labels).size == 2 else None,
        "false_positive_rate": float(fp / (tn + fp)) if tn + fp else None,
        "detection_latency_ms": {"p50": float(np.median(total_ms)), "p95": float(np.percentile(total_ms, 95))},
    }


def evaluate(transactions, labels):
    record_bytes = transactions.read_bytes()
    raw = json.loads(record_bytes)
    x, ids, times, duration = features(raw)
    if len(x) < 100 or len(ids) != len(set(ids)):
        raise ValueError("Use at least 100 transactions with unique IDs")
    fit_end, calibration_end = split_at(times, .60), split_at(times, .80)
    if not (10 <= fit_end < calibration_end < len(x)):
        raise ValueError("Insufficient distinct timestamps for chronological evaluation")
    train, calibration, test = x[:fit_end], x[fit_end:calibration_end], x[calibration_end:]

    forest = IsolationForest(n_estimators=100, random_state=42, n_jobs=1).fit(train)
    center = np.median(train, axis=0)
    scale = np.maximum(1.4826 * np.median(np.abs(train - center), axis=0), .5)

    # Labels are opened only after feature construction, splitting and model fitting.
    with labels.open(newline="") as source:
        truth = {row["transaction_id"]: row["scenario"] for row in csv.DictReader(source)}
    if set(ids) != set(truth):
        raise ValueError("Every synthetic event needs one event label")
    actual = np.asarray([truth[i] != "normal" for i in ids[calibration_end:]], dtype=int)
    if np.unique(actual).size < 2:
        raise ValueError("Holdout must contain both synthetic classes")
    return {
        "dataset": {
            "name": transactions.name, "synthetic": True, "sha256": hashlib.sha256(record_bytes).hexdigest(),
            "records": len(x), "train": len(train), "calibration": len(calibration), "holdout": len(test),
            "holdout_positive": int(actual.sum()), "split": "Chronological 60% / 20% / 20% with timestamp ties kept together",
            "label": "Synthetic scenario events are positive, individual transfers from normal behavior are negative",
        },
        "features": list(FEATURES),
        "models": [
            assess("Isolation Forest", lambda data: -forest.score_samples(data), calibration, test, actual, duration[calibration_end:]),
            assess("Robust statistical baseline", lambda data: np.max(np.abs(data - center) / scale, axis=1), calibration, test, actual, duration[calibration_end:]),
        ],
        "environment": {"python": __import__("platform").python_version(), "platform": __import__("platform").machine(), "scikit_learn": __import__("sklearn").__version__},
        "limitations": [
            "Synthetic performance is sensitive to generator design and class prevalence.",
            "Account identities may recur across periods. The test measures later events in the same simulated network.",
            "Latency covers local feature computation and single-event model scoring. Transport and online graph processing are outside this measurement.",
            "These offline anomaly models do not change deterministic risk scores.",
        ],
    }


if __name__ == "__main__":
    root = Path(__file__).resolve().parents[1] / "datasets"
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--transactions", type=Path, default=root / "demo-transactions.json")
    parser.add_argument("--labels", type=Path, default=root / "demo-labels.csv")
    parser.add_argument("--out", type=Path, default=root / "model-evaluation.json")
    args = parser.parse_args()
    args.out.write_text(json.dumps(evaluate(args.transactions, args.labels), indent=2, allow_nan=False) + "\n")
