"""Local comparison of structural and background-edge features using aggregate counts."""

import argparse
import csv
import hashlib
import io
import json
import math
import os
import platform
import random
import struct
import sys
import tempfile
import zipfile
import zlib
from collections import Counter, defaultdict
from contextlib import closing, contextmanager
from pathlib import Path

import numpy as np
import sklearn
from sklearn.linear_model import LogisticRegression
from sklearn.metrics import auc, average_precision_score, confusion_matrix, precision_recall_curve, roc_auc_score
from sklearn.model_selection import StratifiedGroupKFold
from sklearn.preprocessing import StandardScaler

SPLITS = ("train", "calibration", "holdout")
MAX_PREFIX_BYTES = 512 << 20
MAX_BACKGROUND_ROWS = 5_000_000
FULL_BACKGROUND_ROWS = 196_215_606
MAX_BACKGROUND_ARCHIVE_BYTES = 25_000_000_000
MAX_BACKGROUND_CSV_BYTES = 90_000_000_000
MAX_BACKGROUND_LINE_BYTES = 128 << 10
MAX_CLUSTER_ID_DIGITS = 20
MAX_LABELED_ROWS = 1_000_000
MAX_GROUP_NODES = 128
MAX_GROUP_EDGES = 256
MIN_LABELS_PER_CLASS = 20
MIN_MEMBER_COVERAGE = 0.5
MIN_CLASS_RATE = 0.20


def sha256(path):
    with path.open("rb") as src:
        return hashlib.file_digest(src, "sha256").hexdigest()


@contextmanager
def csv_input(path, member):
    if path.suffix.lower() == ".zip":
        with zipfile.ZipFile(path) as archive:
            names = [name for name in archive.namelist() if Path(name).name == member]
            if len(names) != 1:
                raise ValueError(f"Expected exactly one ZIP member named {member}")
            with archive.open(names[0]) as raw, io.TextIOWrapper(raw, encoding="utf-8-sig", newline="") as text:
                yield csv.DictReader(text)
    else:
        with path.open(encoding="utf-8-sig", newline="") as text:
            yield csv.DictReader(text)


def background_lines(path):
    """Read complete ordered lines of a DEFLATE member, without installing or extracting it."""
    if path.stat().st_size > MAX_PREFIX_BYTES:
        raise ValueError("Compressed prefix exceeds 512 MiB")
    with path.open("rb") as src:
        fields = struct.unpack("<4s5H3I2H", src.read(30))
        magic, _, flags, method = fields[:4]
        if magic != b"PK\x03\x04" or flags & 1 or method != 8:
            raise ValueError("Expected an unencrypted ZIP DEFLATE member")
        if Path(src.read(fields[-2]).decode()).name != "background_edges.csv":
            raise ValueError("The first ZIP member must be background_edges.csv")
        src.seek(fields[-1], io.SEEK_CUR)
        decoder = zlib.decompressobj(-zlib.MAX_WBITS)
        carry = b""
        while compressed := src.read(64 << 10):
            while compressed:
                chunk = decoder.decompress(compressed, 1 << 20)
                pending = carry + chunk
                lines = pending.split(b"\n")
                carry = lines.pop()
                if len(carry) > MAX_BACKGROUND_LINE_BYTES:
                    raise ValueError("Background CSV contains an oversized row")
                for line in lines:
                    if len(line) > MAX_BACKGROUND_LINE_BYTES:
                        raise ValueError("Background CSV contains an oversized row")
                    yield line
                if decoder.eof:
                    if carry:
                        yield carry
                    return
                compressed = decoder.unconsumed_tail
        # A real prefix often finishes midway through a row. Discard that row.


@contextmanager
def full_background_input(path):
    size = path.stat().st_size
    if size > MAX_BACKGROUND_ARCHIVE_BYTES:
        raise ValueError("Background archive exceeds 25 GB")
    with zipfile.ZipFile(path) as archive:
        members = archive.infolist()
        if len(members) != 1 or Path(members[0].filename).name != "background_edges.csv":
            raise ValueError("Expected a single ZIP member named background_edges.csv")
        member = members[0]
        if member.compress_type != zipfile.ZIP_DEFLATED or member.flag_bits & 1:
            raise ValueError("Expected an unencrypted ZIP DEFLATE member")
        if not 0 < member.file_size <= MAX_BACKGROUND_CSV_BYTES:
            raise ValueError("Background CSV size must be between 1 byte and 90 GB")
        metadata = {"archive_bytes": size, "csv_bytes": member.file_size, "csv_crc32": f"{member.CRC:08x}"}
        with archive.open(member) as raw, io.BufferedReader(raw, buffer_size=1 << 20) as buffered:
            yield metadata, iter(lambda: buffered.readline(MAX_BACKGROUND_LINE_BYTES + 1), b"")


def take_sample(labels, limit, seed, positive_fraction):
    ids = sorted(labels)
    rng = random.Random(seed)
    positives = [group for group in ids if labels[group]]
    negatives = [group for group in ids if not labels[group]]
    if not positives or not negatives or not 0 < positive_fraction < 1:
        raise ValueError("Sampling requires both source classes")
    total = min(limit, len(ids), int(len(positives) / positive_fraction), int(len(negatives) / (1 - positive_fraction)))
    positive_count = round(total * positive_fraction)
    return sorted(rng.sample(positives, positive_count) + rng.sample(negatives, total - positive_count))


def shared_cluster_components(groups):
    parent = {group: group for group in groups}
    owner = {}

    def root(group):
        while parent[group] != group:
            parent[group] = parent[parent[group]]
            group = parent[group]
        return group

    for group, members in sorted(groups.items()):
        for node in sorted(members):
            previous = owner.setdefault(node, group)
            parent[root(group)] = root(previous)
    return {group: root(group) for group in sorted(groups)}


def shared_cluster_split(groups, labels, seed):
    components = shared_cluster_components(groups)
    ids = list(components)
    if len(set(components.values())) < 5 or min(Counter(labels[group] for group in ids).get(label, 0) for label in (True, False)) < 5:
        raise ValueError("Stratification requires five independent groups and five examples of each source class")
    splitter = StratifiedGroupKFold(n_splits=5, shuffle=True, random_state=seed)
    holdouts = splitter.split(np.zeros(len(ids)), [labels[group] for group in ids], list(components.values()))
    out = {group: "train" for group in ids}
    for stage in ("holdout", "calibration"):
        _, indices = next(holdouts)
        for i in indices:
            out[ids[i]] = stage
    return out


def ratio(a, b):
    return a / b if b else 0.0


def structure(members, edges):
    n, m = len(members), len(edges)
    inbound = Counter(target for _, target in edges)
    outbound = Counter(source for source, _ in edges)
    adj = defaultdict(set)
    for source, target in edges:
        adj[source].add(target)
        adj[target].add(source)
    wedges = closed = 0
    for neighbors in adj.values():
        ordered = sorted(neighbors)
        for index, a in enumerate(ordered):
            for b in ordered[index + 1:]:
                wedges += 1
                closed += b in adj[a]
    return [
        math.log1p(n), ratio(m, n * (n - 1)),
        ratio(sum(not inbound[node] and bool(outbound[node]) for node in members), n),
        ratio(sum(not outbound[node] and bool(inbound[node]) for node in members), n),
        ratio(sum(inbound[node] == outbound[node] == 1 for node in members), n),
        ratio(sum(inbound[node] >= 2 for node in members), n),
        ratio(sum(outbound[node] >= 2 for node in members), n),
        ratio(sum((b, a) in edges for a, b in edges), m),
        ratio(sum(not inbound[node] and not outbound[node] for node in members), n),
        ratio(max(inbound.values(), default=0), m),
        ratio(max(outbound.values(), default=0), m),
        ratio(closed, wedges),
    ]


def observe_background(path, by_node, groups, split, row_limit):
    with closing(background_lines(path)) as lines:
        return observe_background_lines(lines, by_node, groups, split, row_limit)


def observe_background_lines(
    lines, by_node, groups, split, row_limit, *, cluster_degrees=None, progress=None, incident_output=None,
    neighbor_counts=None,
):
    observed = set()
    events = defaultdict(lambda: [0, 0, 0])
    header = next(lines, b"").strip().removeprefix(b"\xef\xbb\xbf").split(b",", 3)
    if header[:2] != [b"clId1", b"clId2"]:
        raise ValueError("Background CSV must start with clId1,clId2")
    if incident_output is not None:
        if header[:3] != [b"clId1", b"clId2", b"txId"]:
            raise ValueError("An incident export requires the first three columns clId1,clId2,txId")
        incident_output.write(b"clId1,clId2,txId\n")
    node_split = {node: split[memberships[0]] for node, memberships in by_node.items()} if split is not None else {}
    count = matched = cross_partition = 0
    row_limit_hit = False
    next_progress = 10_000_000
    for line in lines:
        if count == row_limit:
            row_limit_hit = True
            break
        if len(line) > MAX_BACKGROUND_LINE_BYTES:
            raise ValueError("Background CSV contains an oversized row")
        parts = line.split(b",", 2)
        if (len(parts) != 3 or not parts[0].isdigit() or not parts[1].isdigit()
                or len(parts[0]) > MAX_CLUSTER_ID_DIGITS or len(parts[1]) > MAX_CLUSTER_ID_DIGITS):
            raise ValueError(f"Malformed background CSV record {count + 1}")
        source, target = int(parts[0]), int(parts[1])
        count += 1
        if progress is not None and count == next_progress:
            progress(count)
            next_progress += 10_000_000
        left, right = by_node.get(source, ()), by_node.get(target, ())
        if not (left or right):
            continue
        if incident_output is not None:
            tx_id = parts[2].split(b",", 1)[0].rstrip(b"\r\n")
            if not tx_id.isdigit() or len(tx_id) > MAX_CLUSTER_ID_DIGITS:
                raise ValueError(f"Malformed background transaction ID on record {count}")
            incident_output.write(b",".join((parts[0], parts[1], tx_id)) + b"\n")
        if cluster_degrees is not None:
            if left:
                cluster_degrees[source][1] += 1
            if right:
                cluster_degrees[target][0] += 1
        if split is not None and left and right and node_split[source] != node_split[target]:
            cross_partition += 1
            continue
        matched += 1
        if left:
            observed.add(source)
        if right:
            observed.add(target)
        for group in left:
            if target in groups[group]:
                events[group][2] += 1
            else:
                events[group][1] += 1
                if neighbor_counts is not None:
                    neighbor_counts[group][1][target] += 1
        for group in right:
            if source not in groups[group]:
                events[group][0] += 1
                if neighbor_counts is not None:
                    neighbor_counts[group][0][source] += 1
    if not count:
        raise ValueError("Background CSV contains no complete records")
    coverage = {group: ratio(len(members.intersection(observed)), len(members)) for group, members in groups.items()}
    return count, matched, cross_partition, row_limit_hit, observed, events, coverage


def observe_full_background(
    path, by_node, groups, split, *, expected_rows=None, progress=None, incident_output=None, neighbor_counts=None,
):
    if expected_rows is None:
        expected_rows = FULL_BACKGROUND_ROWS
    cluster_degrees = {node: [0, 0] for node in by_node}
    with full_background_input(path) as (metadata, lines):
        observation = observe_background_lines(
            lines, by_node, groups, split, expected_rows,
            cluster_degrees=cluster_degrees, progress=progress, incident_output=incident_output,
            neighbor_counts=neighbor_counts)
        rows, matched, excluded, row_limit_hit, observed, _, coverage = observation
        if row_limit_hit or rows != expected_rows:
            qualifier = "at least " if row_limit_hit else ""
            raise ValueError(f"Expected {expected_rows} background rows, read {qualifier}{rows + int(row_limit_hit)}")
    # The reader reached EOF and zipfile checked the member CRC before these counts are used.
    direction = Counter((bool(incoming), bool(outgoing)) for incoming, outgoing in cluster_degrees.values())
    clusters_with_incident_rows = {node for node, degrees in cluster_degrees.items() if any(degrees)}
    audit = {
        **metadata, "crc32_verified": True, "rows": rows, "expected_rows": expected_rows,
        "rows_touching_selected_clusters": matched + excluded,
        "excluded_cross_partition_rows": excluded, "rows_used_for_features": matched,
        "clusters_checked": len(cluster_degrees),
        "clusters_with_incident_rows": len(cluster_degrees) - direction[False, False],
        "clusters_with_no_incident_rows": direction[False, False],
        "clusters_with_incoming_only": direction[True, False],
        "clusters_with_outgoing_only": direction[False, True],
        "clusters_with_both_directions": direction[True, True],
        "groups_with_every_member_incident": sum(members <= clusters_with_incident_rows for members in groups.values()),
        "groups_with_no_members_incident": sum(members.isdisjoint(clusters_with_incident_rows) for members in groups.values()),
        "incident_incoming_endpoint_count": sum(degrees[0] for degrees in cluster_degrees.values()),
        "incident_outgoing_endpoint_count": sum(degrees[1] for degrees in cluster_degrees.values()),
        "clusters_retained_after_partition_filter": len(observed),
        "groups_with_all_members_retained_after_partition_filter": sum(value == 1.0 for value in coverage.values()),
    }
    return observation, audit


def class_counts(ids, labels, split):
    counts = Counter((split[group], labels[group]) for group in ids)
    return {stage: {"suspicious": counts[stage, True], "licit": counts[stage, False]} for stage in SPLITS}


def threshold_from_calibration(y, probs):
    positives = int(np.count_nonzero(y))
    negatives = len(y) - positives
    tp = fp = 0
    best, threshold = -1.0, None
    ordered = sorted(zip(probs, y), key=lambda row: -row[0])
    for i, (score, label) in enumerate(ordered):
        tp += int(label)
        fp += 1 - int(label)
        if i + 1 < len(ordered) and score == ordered[i + 1][0]:
            continue
        if ratio(tp, positives) < MIN_CLASS_RATE or ratio(negatives - fp, negatives) < MIN_CLASS_RATE:
            continue
        f1 = ratio(2 * tp, positives + tp + fp)
        if f1 > best:
            best, threshold = f1, float(score)
    return threshold


def score_splits(ids, labels, split, features, seed):
    subsets = [[group for group in ids if split[group] == stage] for stage in SPLITS]
    x = [np.asarray([features[group] for group in subset]) for subset in subsets]
    y = [np.asarray([labels[group] for group in subset]) for subset in subsets]
    scale = StandardScaler().fit(x[0])
    model = LogisticRegression(class_weight="balanced", max_iter=1000, random_state=seed)
    model.fit(scale.transform(x[0]), y[0])
    calibration = model.predict_proba(scale.transform(x[1]))[:, 1]
    holdout = model.predict_proba(scale.transform(x[2]))[:, 1]
    return (y[1], calibration), (y[2], holdout)


def measure(ids, labels, split, features, seed):
    (calibration_labels, calibration), (holdout_labels, holdout) = score_splits(ids, labels, split, features, seed)
    threshold = threshold_from_calibration(calibration_labels, calibration)
    precision, recall, _ = precision_recall_curve(holdout_labels, holdout)
    result = {
        "roc_auc": float(roc_auc_score(holdout_labels, holdout)),
        "pr_auc": float(auc(recall, precision)),
        "average_precision": float(average_precision_score(holdout_labels, holdout)),
        "holdout_prevalence": float(holdout_labels.mean()),
        "calibration_threshold": threshold,
    }
    if threshold is not None:
        tn, fp, fn, tp = map(int, confusion_matrix(holdout_labels, holdout >= threshold, labels=[False, True]).ravel())
        result.update(precision=ratio(tp, tp + fp), recall=ratio(tp, tp + fn), specificity=ratio(tn, tn + fp),
                      f1=ratio(2 * tp, 2 * tp + fp + fn), confusion={"tp": tp, "fp": fp, "tn": tn, "fn": fn})
    return result, holdout_labels, holdout


def paired_metric_interval(labels, baseline, candidate, components, seed, metric, draws=1_000):
    groups = defaultdict(list)
    for i, component in enumerate(components):
        groups[component].append(i)
    blocks = list(groups.values())
    rng = np.random.default_rng(seed)
    estimates = []
    for _ in range(draws):
        source = rng.integers(len(blocks), size=len(blocks))
        indices = np.concatenate([blocks[i] for i in source])
        y = labels[indices]
        if y.min() == y.max():
            continue
        estimates.append(metric(y, candidate[indices]) - metric(y, baseline[indices]))
    return {
        "delta": float(metric(labels, candidate) - metric(labels, baseline)),
        "interval_95": np.quantile(estimates, [0.025, 0.975]).tolist() if estimates else None,
        "valid_resamples": len(estimates),
        "draws": draws,
        "holdout_component_blocks": len(blocks),
    }


def paired_roc_interval(labels, baseline, candidate, components, seed, draws=1_000):
    result = paired_metric_interval(labels, baseline, candidate, components, seed, roc_auc_score, draws)
    return {"candidate_minus_structural_roc_auc": result.pop("delta"), **result}


def sufficient(counts):
    return all(min(counts[stage].values()) >= MIN_LABELS_PER_CLASS for stage in SPLITS)


def read_labels(path):
    labels = {}
    with csv_input(path, "connected_components.csv") as rows:
        for row in rows:
            if row["ccLabel"] not in ("licit", "suspicious"):
                raise ValueError("Expected official licit and suspicious component labels")
            group_id = int(row["ccId"])
            if group_id in labels:
                raise ValueError("Duplicate component label")
            labels[group_id] = row["ccLabel"] == "suspicious"
            if len(labels) > 200_000:
                raise ValueError("Label file exceeds the 200,000-component research bound")
    if not labels:
        raise ValueError("No labeled components are available")
    return labels


def read_members(path, ids):
    groups = {group: set() for group in ids}
    overflow = set()
    with csv_input(path, "nodes.csv") as rows:
        for index, row in enumerate(rows):
            if index == MAX_LABELED_ROWS:
                raise ValueError("The labeled membership file exceeds one million rows")
            group, node = int(row["ccId"]), int(row["clId"])
            if group in groups and group not in overflow:
                groups[group].add(node)
                if len(groups[group]) > MAX_GROUP_NODES:
                    overflow.add(group)
    return {group: members for group, members in groups.items() if members and group not in overflow}


def member_index(groups):
    by_node = defaultdict(list)
    for group, members in groups.items():
        for node in members:
            by_node[node].append(group)
    return by_node


def coverage_sample(args, labels, source_prevalence):
    groups = read_members(args.nodes, labels)
    rows, matched, _, limited, observed, _, coverage = observe_background(
        args.background_prefix, member_index(groups), groups, None, args.max_rows)
    eligible = {group: labels[group] for group, value in coverage.items() if value >= MIN_MEMBER_COVERAGE}
    ids = take_sample(eligible, args.groups, args.seed, source_prevalence)
    return ids, {
        "labeled_groups_with_members": len(groups),
        "background_rows": rows, "rows_touching_labeled_clusters": matched, "row_limit_hit": limited,
        "observed_clusters": len(observed), "coverage_eligible_groups": len(eligible),
        "coverage_eligible_suspicious": sum(eligible.values()),
        "coverage_eligible_licit": len(eligible) - sum(eligible.values()),
        "groups_sampled_at_source_prevalence": len(ids),
    }


def load_bounded_groups(nodes_path, edges_path, ids):
    groups = read_members(nodes_path, ids)
    by_node = member_index(groups)
    overflow = set()
    edges = {group: set() for group in groups}
    with csv_input(edges_path, "edges.csv") as rows:
        for index, edge in enumerate(rows):
            if index == MAX_LABELED_ROWS:
                raise ValueError("The labeled edge file exceeds one million rows")
            a, b = int(edge["clId1"]), int(edge["clId2"])
            if a == b:
                continue
            for group in by_node.get(a, ()):
                if b in groups[group] and group not in overflow:
                    edges[group].add((a,b))
                    if len(edges[group]) > MAX_GROUP_EDGES:
                        overflow.add(group)
    admitted = {group: members for group, members in groups.items() if group not in overflow}
    return admitted, edges


def partition_fingerprint(groups, split):
    digest = hashlib.sha256()
    for group in sorted(groups):
        digest.update(json.dumps([group, sorted(groups[group]), split[group]], separators=(",", ":")).encode() + b"\n")
    return digest.hexdigest()


def context_values(coverage, events):
    incoming, outgoing, internal = events
    external = incoming + outgoing
    return [
        coverage, math.log1p(incoming), math.log1p(outgoing),
        math.log1p(internal), ratio(incoming, external), ratio(external, external + internal),
    ]


def evaluate(args, incident_output=None):
    labels = read_labels(args.labels)
    source_prevalence = ratio(sum(labels.values()), len(labels))
    census = None
    if args.cohort == "covered":
        ids, census = coverage_sample(args, labels, source_prevalence)
    else:
        ids = take_sample(labels, args.groups, args.seed, source_prevalence)
    groups, edges = load_bounded_groups(args.nodes, args.edges, ids)
    by_node = member_index(groups)
    ids = sorted(groups)
    split = shared_cluster_split(groups, labels, args.seed)
    counts = class_counts(ids, labels, split)
    structural = {group: structure(groups[group], edges[group]) for group in ids}
    full_audit = None
    if args.background_archive is not None:
        observation, full_audit = observe_full_background(
            args.background_archive, by_node, groups, split, incident_output=incident_output,
            progress=lambda rows: print(f"Read {rows:,} background rows", file=sys.stderr, flush=True))
    else:
        observation = observe_background(args.background_prefix, by_node, groups, split, args.max_rows)
    num_rows, matched, cross_partition, row_limit_hit, observed, events, coverage = observation
    covered_ids = [group for group in ids if coverage[group] >= MIN_MEMBER_COVERAGE]
    covered_counts = class_counts(covered_ids, labels, split)
    result = {
        "design": {"cohort": args.cohort, "seed": args.seed, "requested_groups": args.groups, "groups_after_bounds": len(ids),
                   "source_suspicious_fraction": source_prevalence,
                   "cluster_disjoint": True, "partition_strategy": "stratified group five-fold, fixed folds 0 and 1",
                   "minimum_per_class_per_partition": MIN_LABELS_PER_CLASS,
                   "partition_membership_sha256": partition_fingerprint(groups, split)},
        "environment": {"python": platform.python_version(), "machine": platform.machine(),
                        "numpy": np.__version__, "scikit_learn": sklearn.__version__},
        "provenance_sha256": {name: sha256(getattr(args, name)) for name in ("labels", "nodes", "edges")},
        "partitions": counts,
    }
    if full_audit is not None:
        result["background_archive"] = full_audit
        comparison_ids, comparison_counts = ids, counts
        comparison_key, candidate_key = "matched_full_comparison", "structural_plus_full_context"
        blocked = "Partitions contain too few examples of at least one source class."
    else:
        result["design"].update(minimum_member_coverage=MIN_MEMBER_COVERAGE, maximum_background_rows=args.max_rows)
        result["provenance_sha256"]["background_prefix"] = sha256(args.background_prefix)
        result["background_prefix"] = {
            "compressed_bytes": args.background_prefix.stat().st_size, "rows": num_rows,
            "rows_touching_selected_clusters": matched, "excluded_cross_partition_rows": cross_partition,
            "row_limit_hit": row_limit_hit, "selected_clusters": len(by_node), "observed_clusters": len(observed),
            "groups_with_any_coverage": sum(value > 0 for value in coverage.values()),
            "groups_with_half_or_more_members_observed": len(covered_ids),
            "partitions_at_minimum_coverage": covered_counts,
        }
        comparison_ids, comparison_counts = covered_ids, covered_counts
        comparison_key, candidate_key = "matched_prefix_comparison", "structural_plus_prefix"
        blocked = "Coverage-qualified partitions contain too few examples of at least one source class."
    if census is not None:
        result["coverage_census"] = census
    natural_baseline = None
    if sufficient(counts):
        natural_baseline = measure(ids, labels, split, structural, args.seed)
        result["structural_on_natural_sample"] = natural_baseline[0]
    else:
        result["structural_evaluation_blocked"] = "Partitions contain too few examples of at least one source class."
    if sufficient(comparison_counts):
        context = {}
        for group in comparison_ids:
            context[group] = structural[group] + context_values(coverage[group], events.get(group, (0, 0, 0)))
        if comparison_ids == ids:
            baseline, heldout_labels, baseline_scores = natural_baseline
        else:
            baseline, heldout_labels, baseline_scores = measure(comparison_ids, labels, split, structural, args.seed)
        candidate, _, candidate_scores = measure(comparison_ids, labels, split, context, args.seed)
        components = shared_cluster_components(groups)
        holdout_blocks = [components[group] for group in comparison_ids if split[group] == "holdout"]
        result[comparison_key] = {
            "structural": baseline,
            candidate_key: candidate,
            "paired_cluster_bootstrap": paired_roc_interval(
                heldout_labels, baseline_scores, candidate_scores, holdout_blocks, args.seed),
        }
    else:
        result["comparison_blocked"] = blocked
    return result


def evaluate_with_incident_export(args):
    destination = args.incident_edges
    if destination.exists():
        raise FileExistsError(f"Incident export already exists: {destination}")
    output = tempfile.NamedTemporaryFile(mode="w+b", dir=destination.parent, prefix=".incident-", delete=False)
    temporary_path = Path(output.name)
    try:
        with output:
            result = evaluate(args, incident_output=output)
            output.flush()
            result["background_archive"]["incident_export_bytes"] = output.tell()
            result["background_archive"]["incident_export_sha256"] = sha256(temporary_path)
            os.fsync(output.fileno())
        os.link(temporary_path, destination)
        return result
    finally:
        temporary_path.unlink()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("labels", "nodes", "edges"):
        parser.add_argument("--" + name, required=True, type=Path)
    background = parser.add_mutually_exclusive_group(required=True)
    background.add_argument("--background-prefix", type=Path)
    background.add_argument("--background-archive", type=Path)
    parser.add_argument("--incident-edges", type=Path, help="Local CSV projection of incident rows from a verified full archive")
    parser.add_argument("--groups", type=int, default=16_000, metavar="1000..24000")
    parser.add_argument("--cohort", choices=("population", "covered"), default="population")
    parser.add_argument("--seed", type=int, default=42)
    parser.add_argument("--max-rows", type=int)
    args = parser.parse_args()
    if args.background_archive and (args.cohort != "population" or args.max_rows is not None):
        parser.error("--background-archive uses the fixed population cohort and the official row count")
    if args.incident_edges and not args.background_archive:
        parser.error("--incident-edges requires --background-archive")
    if args.max_rows is None:
        args.max_rows = MAX_BACKGROUND_ROWS
    if not (0 <= args.seed < 2**32 and 1 <= args.max_rows <= MAX_BACKGROUND_ROWS and 1_000 <= args.groups <= 24_000):
        parser.error("sample size, seed or background row limit outside supported range")
    try:
        result = evaluate_with_incident_export(args) if args.incident_edges is not None else evaluate(args)
        print(json.dumps(result, indent=2, allow_nan=False))
    except (OSError, ValueError, KeyError, EOFError, struct.error, zlib.error, zipfile.BadZipFile) as error:
        parser.exit(2, f"{error}\n")


if __name__ == "__main__":
    main()
