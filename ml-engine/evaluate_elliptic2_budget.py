"""Compare two fixed Elliptic2 models at a common review budget on a new holdout."""

import argparse
import hashlib
import json
import sys
from collections import Counter, defaultdict
from pathlib import Path
from types import SimpleNamespace

import numpy as np

import evaluate_elliptic2_context as context
from evaluate_elliptic2_neighbors import FEATURES, neighbor_values

RESERVE_SEED = 43
RESERVE_SIZE = 3_200
VALIDATION_SEED = 44
VALIDATION_SIZE = 16_000
MINIMUM_VALIDATION_PRECISION_GAIN = 0.01
BUDGET_DENOMINATOR = 20


def exclude_seen_components(memberships, seen):
    components = context.shared_cluster_components(memberships)
    excluded = {components[group] for group in seen}
    return [group for group, component in components.items() if component not in excluded]


def budget_indices(scores, tie_break):
    slots = len(scores) // BUDGET_DENOMINATOR
    return np.lexsort((tie_break, -scores))[:slots]


def budget_metrics(labels, scores, tie_break):
    selected = budget_indices(scores, tie_break)
    hits = int(labels[selected].sum())
    return {
        "reviewed": len(selected), "true_positives": hits, "false_positives": len(selected) - hits,
        "precision_at_budget": context.ratio(hits, len(selected)),
        "recall_at_budget": context.ratio(hits, int(labels.sum())),
    }


def paired_budget_interval(labels, baseline, candidate, tie_break, components, draws=1_000):
    groups = defaultdict(list)
    for index, component in enumerate(components):
        groups[component].append(index)
    blocks = list(groups.values())
    rng = np.random.default_rng(RESERVE_SEED)
    deltas = []
    for _ in range(draws):
        sampled = rng.integers(len(blocks), size=len(blocks))
        indices = np.concatenate([blocks[i] for i in sampled])
        y = labels[indices]
        first = budget_metrics(y, baseline[indices], tie_break[indices])
        second = budget_metrics(y, candidate[indices], tie_break[indices])
        deltas.append(second["precision_at_budget"] - first["precision_at_budget"])
    return np.quantile(deltas, [0.025, 0.975]).tolist()


def validate_prior(args, labels, prevalence, prior, covered):
    for name in ("labels", "nodes", "edges"):
        actual = context.sha256(getattr(args, name))
        if any(report["provenance_sha256"][name] != actual for report in (prior, covered)):
            raise ValueError(f"{name} differs from the prior releases")
    design = prior["design"]
    earlier = context.take_sample(labels, design["requested_groups"], design["seed"], prevalence)
    train_groups, _ = context.load_bounded_groups(args.nodes, args.edges, earlier)
    split = context.shared_cluster_split(train_groups, labels, design["seed"])
    if context.partition_fingerprint(train_groups, split) != design["partition_membership_sha256"]:
        raise ValueError("Prior population split cannot be reproduced")
    if context.sha256(args.background_prefix) != covered["provenance_sha256"]["background_prefix"]:
        raise ValueError("Prior coverage prefix differs from its report")
    covered_design = covered["design"]
    prior_args = SimpleNamespace(
        nodes=args.nodes, background_prefix=args.background_prefix, groups=covered_design["requested_groups"],
        seed=covered_design["seed"], max_rows=covered_design["maximum_background_rows"],
    )
    selected, census = context.coverage_sample(prior_args, labels, prevalence)
    covered_groups, _ = context.load_bounded_groups(args.nodes, args.edges, selected)
    covered_split = context.shared_cluster_split(covered_groups, labels, prior_args.seed)
    if (census != covered["coverage_census"]
            or context.class_counts(covered_groups, labels, covered_split) != covered["partitions"]):
        raise ValueError("Prior coverage split cannot be reproduced")
    return split, set(train_groups) | set(covered_groups)


def reserve_sample(memberships, seen, labels, prevalence, size, seed):
    eligible = exclude_seen_components(memberships, seen)
    return context.take_sample({group: labels[group] for group in eligible}, size, seed, prevalence), len(eligible)


def validate_previous_budget(path, memberships, original, reserve, budget):
    if (budget["reserve_seed"] != RESERVE_SEED or budget["groups_in_reserved_holdout"] != RESERVE_SIZE
            or budget["budget_fraction"] != 1 / BUDGET_DENOMINATOR
            or tuple(budget["candidate_extra_features"]) != FEATURES):
        raise ValueError(f"Budget report at {path} does not describe the earlier experiment")
    prior_split = original | dict.fromkeys(reserve, "holdout")
    prior_groups = {group: memberships[group] for group in prior_split}
    if context.partition_fingerprint(prior_groups, prior_split) != budget["partition_membership_sha256"]:
        raise ValueError("The earlier budget holdout cannot be reproduced")


def gain_at_budget(holdout, minimum):
    baseline, candidate = holdout["baseline"], holdout["candidate"]
    interval = holdout["paired_precision_delta_interval_95"]
    return {
        "minimum_precision_gain": minimum,
        "observed_precision_gain": candidate["precision_at_budget"] - baseline["precision_at_budget"],
        "minimum_additional_hits": int(np.ceil(candidate["reviewed"] * minimum)),
        "observed_additional_hits": candidate["true_positives"] - baseline["true_positives"],
        "minimum_gain_confirmed": round(interval[0], 12) >= minimum,
    }


def evaluate(args):
    prior, covered = (json.loads(path.read_text()) for path in (args.prior_population, args.prior_covered))
    labels = context.read_labels(args.labels)
    prevalence = sum(labels.values()) / len(labels)
    old_split, seen = validate_prior(args, labels, prevalence, prior, covered)
    memberships = context.read_members(args.nodes, labels)
    original = {group: stage for group, stage in old_split.items() if stage != "holdout"}
    seed, size = RESERVE_SEED, RESERVE_SIZE
    reserve, eligible = reserve_sample(memberships, seen, labels, prevalence, size, seed)
    previous_budget = None
    if args.prior_budget is not None:
        previous_budget = json.loads(args.prior_budget.read_text())
        validate_previous_budget(args.prior_budget, memberships, original, reserve, previous_budget)
        seen.update(reserve)
        seed, size = VALIDATION_SEED, VALIDATION_SIZE
        reserve, eligible = reserve_sample(memberships, seen, labels, prevalence, size, seed)
    groups, edges = context.load_bounded_groups(args.nodes, args.edges, sorted(set(original) | set(reserve)))
    if len(reserve) != size or len(groups) != len(original) + size:
        raise ValueError("Admission bounds changed the reserved sample")
    reserved_nodes = {node for group in reserve for node in groups[group]}
    if set(reserve) & seen or any(not memberships[group].isdisjoint(reserved_nodes) for group in seen):
        raise ValueError("The reserve overlaps a previously evaluated cohort")
    split = original | dict.fromkeys(reserve, "holdout")
    counts = context.class_counts(groups, labels, split)
    if not context.sufficient(counts):
        raise ValueError("A partition has too few examples of a source class")
    fingerprint = context.partition_fingerprint(groups, split)
    plan = f"Frozen split {fingerprint}, review budget 1/{BUDGET_DENOMINATOR}"
    if previous_budget is not None:
        plan += f", minimum precision gain {MINIMUM_VALIDATION_PRECISION_GAIN:.2%}"
    print(plan, file=sys.stderr, flush=True)

    neighbors = defaultdict(lambda: (Counter(), Counter()))
    observation, audit = context.observe_full_background(
        args.background_archive, context.member_index(groups), groups, split, neighbor_counts=neighbors,
        progress=lambda rows: print(f"Read {rows:,} background rows", file=sys.stderr, flush=True))
    for key in ("csv_crc32", "csv_bytes", "archive_bytes"):
        if audit[key] != prior["background_archive"][key]:
            raise ValueError("The full background file differs from the earlier verified archive")
    _, _, _, _, _, events, coverage = observation
    baseline = {}
    candidate = {}
    for group in groups:
        baseline[group] = context.structure(groups[group], edges[group]) + context.context_values(
            coverage[group], events.get(group, (0, 0, 0)))
        candidate[group] = baseline[group] + neighbor_values(*neighbors[group])
    ids = sorted(groups)
    (_, calibration_scores), (_, holdout_scores) = context.score_splits(
        ids, labels, split, baseline, prior["design"]["seed"])
    (_, candidate_calibration), (_, candidate_holdout) = context.score_splits(
        ids, labels, split, candidate, prior["design"]["seed"])
    components = context.shared_cluster_components(groups)
    results = {}
    for stage, first, second in (
        ("calibration", calibration_scores, candidate_calibration), ("holdout", holdout_scores, candidate_holdout),
    ):
        stage_ids = [group for group in ids if split[group] == stage]
        y = np.array([labels[group] for group in stage_ids])
        ties = np.argsort(np.argsort([hashlib.sha256(f"{RESERVE_SEED}/{group}".encode()).digest() for group in stage_ids]))
        results[stage] = {
            "baseline": budget_metrics(y, first, ties),
            "candidate": budget_metrics(y, second, ties),
        }
    blocks = [components[group] for group in stage_ids]
    results["holdout"]["paired_precision_delta_interval_95"] = paired_budget_interval(y, first, second, ties, blocks)
    result = {
        "budget_fraction": 1 / BUDGET_DENOMINATOR, "partitions": counts,
        "prior_groups_excluded": len(seen), "eligible_reserve_groups": eligible,
        "groups_in_reserved_holdout": len(reserve), "clusters_in_reserved_holdout": len(reserved_nodes),
        "reserve_seed": seed, "partition_membership_sha256": fingerprint,
        "candidate_extra_features": FEATURES, "background_archive": audit, "paired_draws": 1_000, **results,
    }
    if previous_budget is not None:
        if results["calibration"] != previous_budget["calibration"]:
            raise ValueError("Calibration metrics differ from the earlier budget run")
        result["validation"] = gain_at_budget(results["holdout"], MINIMUM_VALIDATION_PRECISION_GAIN)
        result["validation"]["prior_budget_report_sha256"] = context.sha256(args.prior_budget)
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("labels", "nodes", "edges", "background-archive", "background-prefix", "prior-population", "prior-covered"):
        parser.add_argument("--" + name, required=True, type=Path)
    parser.add_argument("--prior-budget", type=Path, help="Verify the earlier reserve and run independent larger validation")
    try:
        print(json.dumps(evaluate(parser.parse_args()), indent=2, allow_nan=False))
    except (OSError, ValueError, KeyError) as error:
        parser.exit(2, f"{error}\n")


if __name__ == "__main__":
    main()
