"""Measure directed neighbor features on a verified Elliptic2 incident projection."""

import argparse
import hashlib
import io
import json
import math
from collections import Counter, defaultdict
from pathlib import Path

from sklearn.metrics import auc, precision_recall_curve, roc_auc_score

import evaluate_elliptic2_context as context

FEATURES = (
    "log1p_unique_inbound_neighbors",
    "log1p_unique_outbound_neighbors",
    "inbound_edge_concentration",
    "outbound_edge_concentration",
)
PROJECTION_HEADER = b"clId1,clId2,txId\n"


def neighbor_values(inbound, outbound):
    def concentration(neighbors):
        return context.ratio(sum(n * n for n in neighbors.values()), neighbors.total() ** 2)

    return [
        math.log1p(len(inbound)), math.log1p(len(outbound)),
        concentration(inbound), concentration(outbound),
    ]


def pr_auc(labels, scores):
    precision, recall, _ = precision_recall_curve(labels, scores)
    return auc(recall, precision)


def read_projection(path, audit, groups, split, neighbor_counts):
    expected = audit["rows_touching_selected_clusters"]
    if not 1 <= expected <= context.MAX_BACKGROUND_ROWS:
        raise ValueError("Incident projection exceeds the research row bound")
    with path.open("rb") as source:
        size = source.seek(0, io.SEEK_END)
        max_row_bytes = 3 * context.MAX_CLUSTER_ID_DIGITS + 3
        if size != audit["incident_export_bytes"] or size > expected * max_row_bytes + len(PROJECTION_HEADER):
            raise ValueError("Incident projection byte length does not match the full report or row bound")
        source.seek(0)
        digest = hashlib.file_digest(source, "sha256").hexdigest()
        if digest != audit["incident_export_sha256"]:
            raise ValueError("Incident projection SHA-256 does not match the full report")
        source.seek(0)
        if source.read(len(PROJECTION_HEADER)) != PROJECTION_HEADER:
            raise ValueError("Incident projection must contain only clId1,clId2,txId columns")
        source.seek(0)
        observation = context.observe_background_lines(
            source, context.member_index(groups), groups, split, expected, neighbor_counts=neighbor_counts)
    rows, retained, excluded, cut, observed, _, _ = observation
    if (cut or rows != expected or rows != retained + excluded
            or retained != audit["rows_used_for_features"]
            or excluded != audit["excluded_cross_partition_rows"]
            or len(observed) != audit["clusters_retained_after_partition_filter"]):
        raise ValueError("Incident projection counts do not reproduce the full report")
    return observation


def evaluate(args):
    with args.full_report.open() as source:
        reference = json.load(source)
    audit = reference["background_archive"]
    design = reference["design"]
    if (audit["crc32_verified"] is not True or audit["rows"] != context.FULL_BACKGROUND_ROWS
            or design["cohort"] != "population"):
        raise ValueError("Expected a verified full-population background report")
    if not 1_000 <= design["requested_groups"] <= 24_000 or not 0 <= design["seed"] < 2**32:
        raise ValueError("Reference sample size or seed exceeds research bounds")
    for name in ("labels", "nodes", "edges"):
        if context.sha256(getattr(args, name)) != reference["provenance_sha256"][name]:
            raise ValueError(f"The {name} source differs from the full report")
    seed = design["seed"]
    labels = context.read_labels(args.labels)
    selected = context.take_sample(labels, design["requested_groups"], seed, sum(labels.values()) / len(labels))
    groups, edges = context.load_bounded_groups(args.nodes, args.edges, selected)
    ids = sorted(groups)
    split = context.shared_cluster_split(groups, labels, seed)
    if (context.partition_fingerprint(groups, split) != design["partition_membership_sha256"]
            or context.class_counts(ids, labels, split) != reference["partitions"]):
        raise ValueError("Reconstructed partition differs from the full report")

    neighbors = defaultdict(lambda: (Counter(), Counter()))
    _, _, _, _, _, events, coverage = read_projection(args.projection, audit, groups, split, neighbors)
    features = {}
    expanded = {}
    for group in ids:
        features[group] = context.structure(groups[group], edges[group]) + context.context_values(
            coverage[group], events.get(group, (0, 0, 0)))
        expanded[group] = features[group] + neighbor_values(*neighbors[group])
    baseline, holdout_labels, scores = context.measure(ids, labels, split, features, seed)
    previous = reference["matched_full_comparison"]["structural_plus_full_context"]
    if any(not math.isclose(baseline[key], previous[key], rel_tol=0, abs_tol=1e-10) for key in ("roc_auc", "pr_auc")):
        raise ValueError("Projection baseline metrics do not reproduce the full report")
    candidate, _, candidate_scores = context.measure(ids, labels, split, expanded, seed)
    components = context.shared_cluster_components(groups)
    blocks = [components[group] for group in ids if split[group] == "holdout"]
    return {
        "design": design,
        "partitions": reference["partitions"],
        "incident_rows": audit["rows_touching_selected_clusters"],
        "incident_projection_sha256": audit["incident_export_sha256"],
        "baseline_full_context": baseline,
        "candidate_with_neighbors": candidate,
        "candidate_extra_features": FEATURES,
        "paired_cluster_bootstrap": {
            name: context.paired_metric_interval(holdout_labels, scores, candidate_scores, blocks, seed, metric)
            for name, metric in (("roc_auc", roc_auc_score), ("pr_auc", pr_auc))
        },
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("full-report", "projection", "labels", "nodes", "edges"):
        parser.add_argument("--" + name, required=True, type=Path)
    try:
        print(json.dumps(evaluate(parser.parse_args()), indent=2, allow_nan=False))
    except (OSError, ValueError, KeyError, TypeError) as error:
        parser.exit(2, f"{error}\n")


if __name__ == "__main__":
    main()
