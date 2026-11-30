import hashlib
import io
import math
import tempfile
import unittest
import zipfile
from argparse import Namespace
from collections import Counter, defaultdict
from pathlib import Path
from unittest.mock import patch

import numpy as np

from evaluate_elliptic2_context import (
    background_lines,
    evaluate_with_incident_export,
    observe_background,
    observe_full_background,
    paired_roc_interval,
    shared_cluster_components,
    shared_cluster_split,
    structure,
    take_sample,
    threshold_from_calibration,
)
from evaluate_elliptic2_neighbors import neighbor_values, read_projection
from evaluate_elliptic2_budget import budget_metrics, exclude_seen_components, gain_at_budget, paired_budget_interval


class Elliptic2ContextTests(unittest.TestCase):
    def test_reserved_cohort_excludes_transitively_shared_clusters(self):
        groups = {1: {10}, 2: {10, 20}, 3: {20, 30}, 4: {40}, 5: {50}}
        self.assertEqual(exclude_seen_components(groups, {1, 5}), [4])

    def test_fixed_budget_uses_same_capacity_and_label_free_ties(self):
        scores = np.ones(40)
        tie_break = np.arange(40)[::-1]
        labels = np.zeros(40, dtype=bool)
        labels[[0, 38]] = True
        report = budget_metrics(labels, scores, tie_break)
        self.assertEqual(report, {"reviewed": 2, "true_positives": 1, "false_positives": 1,
                                  "precision_at_budget": .5, "recall_at_budget": .5})
        self.assertEqual(paired_budget_interval(labels, scores, scores, tie_break, range(40), draws=20), [0, 0])

    def test_budget_gain_requires_the_confidence_bound_to_reach_the_minimum(self):
        holdout = {
            "baseline": {"precision_at_budget": .02, "true_positives": 16},
            "candidate": {"reviewed": 800, "precision_at_budget": .035, "true_positives": 28},
            "paired_precision_delta_interval_95": [.005, .025],
        }
        gain = gain_at_budget(holdout, .01)
        self.assertEqual(gain["minimum_additional_hits"], 8)
        self.assertEqual(gain["observed_additional_hits"], 12)
        self.assertFalse(gain["minimum_gain_confirmed"])
        holdout["paired_precision_delta_interval_95"][0] = .01
        self.assertTrue(gain_at_budget(holdout, .01)["minimum_gain_confirmed"])

    def test_neighbor_projection_counts_only_external_edges_within_partition_policy(self):
        raw = (b"clId1,clId2,txId\n"
               b"90,10,1\n90,11,2\n91,10,3\n10,90,4\n10,11,5\n11,20,6\n")
        audit = {
            "incident_export_bytes": len(raw),
            "incident_export_sha256": hashlib.sha256(raw).hexdigest(),
            "rows_touching_selected_clusters": 6,
            "rows_used_for_features": 5,
            "excluded_cross_partition_rows": 1,
            "clusters_retained_after_partition_filter": 2,
        }
        groups, split = {1: {10, 11}, 2: {20}}, {1: "train", 2: "holdout"}
        neighbors = defaultdict(lambda: (Counter(), Counter()))
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "incident.csv"
            path.write_bytes(raw)
            read_projection(path, audit, groups, split, neighbors)
            self.assertEqual(neighbors[1], (Counter({90: 2, 91: 1}), Counter({90: 1})))
            self.assertEqual(neighbor_values(*neighbors[1]), [math.log1p(2), math.log1p(1), 5 / 9, 1])
            self.assertEqual(neighbor_values(*neighbors[2]), [0, 0, 0, 0])
            path.write_bytes(raw.replace(b"90,10,1", b"92,10,1"))
            with self.assertRaisesRegex(ValueError, "SHA-256"):
                read_projection(path, audit, groups, split, neighbors)

    def test_full_comparison_publishes_incident_projection_only_after_verification(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            args = Namespace(
                labels=root / "connected_components.csv", nodes=root / "nodes.csv", edges=root / "edges.csv",
                background_archive=root / "background.zip", incident_edges=root / "incident.csv",
                cohort="population", seed=42, groups=1_000,
            )
            labels = [(i, "suspicious" if i % 2 else "licit") for i in range(300)]
            args.labels.write_text("ccId,ccLabel\n" + "".join(f"{i},{label}\n" for i, label in labels))
            args.nodes.write_text("ccId,clId\n" + "".join(f"{i},{i}\n" for i, _ in labels))
            args.edges.write_text("clId1,clId2\n")
            edges = "1001,1,1,opaque\n2,1001,2,opaque\n1001,1002,3,opaque\n"
            with zipfile.ZipFile(args.background_archive, "w", compression=zipfile.ZIP_DEFLATED) as archive:
                archive.writestr("background_edges.csv", "clId1,clId2,txId,meta\n" + edges)
            with patch("evaluate_elliptic2_context.FULL_BACKGROUND_ROWS", 4):
                with self.assertRaisesRegex(ValueError, "Expected 4"):
                    evaluate_with_incident_export(args)
            self.assertFalse(args.incident_edges.exists())
            self.assertFalse(list(root.glob(".incident-*")))
            with patch("evaluate_elliptic2_context.FULL_BACKGROUND_ROWS", 3):
                report = evaluate_with_incident_export(args)
            with self.assertRaises(FileExistsError):
                evaluate_with_incident_export(args)
            self.assertEqual(args.incident_edges.read_bytes(), b"clId1,clId2,txId\n1001,1,1\n2,1001,2\n")
            comparison = report["matched_full_comparison"]
            self.assertEqual(report["structural_on_natural_sample"], comparison["structural"])
            self.assertEqual(report["background_archive"]["clusters_checked"], 300)
            self.assertEqual(report["background_archive"]["clusters_with_no_incident_rows"], 298)
            self.assertEqual(report["background_archive"]["incident_export_bytes"], args.incident_edges.stat().st_size)
            self.assertEqual(len(report["background_archive"]["incident_export_sha256"]), 64)

    def test_full_audit_counts_cross_partition_and_zero_degree_clusters(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "background.zip"
            with zipfile.ZipFile(path, "w", compression=zipfile.ZIP_DEFLATED) as archive:
                archive.writestr("background_edges.csv", "clId1,clId2,txId\n10,20,1\n90,10,2\n11,11,3\n91,92,4")
            groups = {1: {10, 11}, 2: {20, 21}}
            by_node = {10: [1], 11: [1], 20: [2], 21: [2]}
            split = {1: "train", 2: "holdout"}
            projection = io.BytesIO()
            observation, audit = observe_full_background(
                path, by_node, groups, split, expected_rows=4, incident_output=projection)
            self.assertTrue(audit["crc32_verified"])
            self.assertEqual(audit["rows_touching_selected_clusters"], 3)
            self.assertEqual(audit["excluded_cross_partition_rows"], 1)
            self.assertEqual(audit["clusters_with_incoming_only"], 1)
            self.assertEqual(audit["clusters_with_both_directions"], 2)
            self.assertEqual(audit["clusters_with_no_incident_rows"], 1)
            self.assertEqual(audit["clusters_retained_after_partition_filter"], 2)
            self.assertEqual(audit["incident_incoming_endpoint_count"], 3)
            self.assertEqual(audit["incident_outgoing_endpoint_count"], 2)
            self.assertEqual(dict(observation[5]), {1: [1, 0, 1]})
            self.assertEqual(projection.getvalue(), b"clId1,clId2,txId\n10,20,1\n90,10,2\n11,11,3\n")
            for expected in (3, 5):
                with self.subTest(expected=expected), self.assertRaisesRegex(ValueError, f"Expected {expected}"):
                    observe_full_background(path, by_node, groups, split, expected_rows=expected)

            corrupted = bytearray(path.read_bytes())
            central = corrupted.index(b"PK\x01\x02")
            corrupted[central + 16] ^= 1
            path.write_bytes(corrupted)
            with self.assertRaisesRegex(zipfile.BadZipFile, "Bad CRC"):
                observe_full_background(path, by_node, groups, split, expected_rows=4)

    def test_split_is_reproducible_and_keeps_transitive_overlaps_together(self):
        groups = {1: {11, 12}, 2: {12, 13}, 3: {13, 14}, 4: {21}}
        components = shared_cluster_components(groups)
        self.assertEqual(components[1], components[2])
        self.assertEqual(components[2], components[3])
        groups.update({i: {i + 100} for i in range(5, 205)})
        labels = {group: group % 4 == 0 for group in groups}
        assignments = shared_cluster_split(groups, labels, 42)
        self.assertEqual(assignments, shared_cluster_split(groups, labels, 42))
        self.assertEqual(assignments[1], assignments[2])
        self.assertEqual(assignments[2], assignments[3])
        for stage in ("calibration", "holdout"):
            members = [labels[group] for group, value in assignments.items() if value == stage]
            self.assertGreater(sum(members), 5)
            self.assertLess(abs(sum(members) / len(members) - .25), .08)

    def test_sample_preserves_source_class_ratio(self):
        labels = {i: i < 20 for i in range(1_000)}
        sample = take_sample(labels, 500, 42, .02)
        self.assertEqual(len(sample), 500)
        self.assertEqual(sum(labels[i] for i in sample), 10)
        coverage_biased = {i: i < 20 for i in range(100)}
        adjusted = take_sample(coverage_biased, 100, 42, .05)
        self.assertEqual(len(adjusted), 84)
        self.assertEqual(sum(coverage_biased[i] for i in adjusted), 4)

    def test_cross_partition_edges_do_not_count_as_context(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "background.prefix"
            with zipfile.ZipFile(path, "w", compression=zipfile.ZIP_DEFLATED) as archive:
                archive.writestr("background_edges.csv", "clId1,clId2,txId\n10,11,1\n11,20,2\n90,10,3\n20,91,4\n")
            groups = {1: {10, 11}, 2: {20}}
            rows, matched, excluded, hit_limit, observed, events, coverage = observe_background(
                path, {10: [1], 11: [1], 20: [2]}, groups, {1: "train", 2: "holdout"}, 20)
        self.assertEqual((rows, matched, excluded, hit_limit), (4, 3, 1, False))
        self.assertEqual(observed, {10, 11, 20})
        self.assertEqual(dict(events), {1: [1, 0, 1], 2: [0, 1, 0]})
        self.assertEqual(coverage, {1: 1.0, 2: 1.0})

    def test_incomplete_prefix_drops_partial_last_record(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "background.prefix"
            with zipfile.ZipFile(path, "w", compression=zipfile.ZIP_DEFLATED) as archive:
                archive.writestr("background_edges.csv", "clId1,clId2,txId\n" + "".join(
                    f"{i},{i+1},{i+2}\n" for i in range(2000)))
            complete = list(background_lines(path))
            raw = path.read_bytes()
            path.write_bytes(raw[:len(raw) // 2])
            prefix = list(background_lines(path))
        self.assertGreater(len(prefix), 1)
        self.assertLess(len(prefix), len(complete))
        self.assertEqual(prefix, complete[:len(prefix)])

    def test_directed_relay_and_calibration_ties(self):
        features = structure({1, 2, 3, 4}, {(1, 2), (2, 3)})
        self.assertEqual(features[2:9], [.25, .25, .25, 0, 0, 0, .25])
        self.assertEqual(features[9:], [.5, .5, 0])
        self.assertIsNone(threshold_from_calibration([True, False], [.5, .5]))
        self.assertEqual(threshold_from_calibration([True, False], [.7, .3]), .7)

    def test_paired_bootstrap_for_identical_models(self):
        labels = np.asarray([False, True, False, True, False, True])
        scores = np.asarray([.1, .5, .3, .7, .4, .9])
        result = paired_roc_interval(labels, scores, scores, [1, 1, 2, 3, 4, 4], 42, draws=25)
        self.assertEqual(result["candidate_minus_structural_roc_auc"], 0)
        self.assertEqual(result["interval_95"], [0, 0])
        self.assertGreater(result["valid_resamples"], 0)
        self.assertEqual(result["holdout_component_blocks"], 4)
