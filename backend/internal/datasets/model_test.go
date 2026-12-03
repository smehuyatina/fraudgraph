package datasets

import (
	"errors"
	"reflect"
	"testing"
)

func TestEllipticModelUsesTemporalHoldout(t *testing.T) {
	g := &ellipticNetwork{nodes: map[uint64]*ellipticNode{}}
	for offset, step := range []int{1, 30, 40} {
		id := uint64(offset*3 + 1)
		g.nodes[id] = &ellipticNode{step: step, label: "illicit", out: []uint64{id + 1, id + 2}}
		g.nodes[id+1] = &ellipticNode{step: step, label: "licit", in: []uint64{id}}
		g.nodes[id+2] = &ellipticNode{step: step, label: "unknown", in: []uint64{id}}
	}
	x := modelFeatures(1, g)
	g.nodes[1].out = append(g.nodes[1].out, 7)
	if modelFeatures(1, g) != x {
		t.Fatal("future transaction changed the earlier feature vector")
	}
	before, err := trainElliptic(t.Context(), Scan{ID: "example", DatasetSHA256: "fixture"}, g)
	if err != nil {
		t.Fatal(err)
	}
	if before.TrainingLabels != 2 || before.CalibrationLabels != 2 ||
		before.Metrics.Confusion.TP != 1 || before.Metrics.Confusion.TN != 1 {
		t.Fatalf("unexpected holdout %+v", before)
	}
	g.nodes[7].label, g.nodes[8].label = "licit", "illicit"
	after, err := trainElliptic(t.Context(), Scan{ID: "example", DatasetSHA256: "fixture"}, g)
	if err != nil {
		t.Fatal(err)
	}
	if before.Threshold != after.Threshold || !reflect.DeepEqual(before.Coefficients, after.Coefficients) ||
		before.Intercept != after.Intercept || !reflect.DeepEqual(before.Mean, after.Mean) || !reflect.DeepEqual(before.Scale, after.Scale) {
		t.Fatal("holdout labels changed model fitting or calibration")
	}
	if reflect.DeepEqual(before.Metrics, after.Metrics) {
		t.Fatal("holdout labels did not change measured metrics")
	}
	p, err := scoreElliptic(t.Context(), after, g.summarize(), g)
	if err != nil || p.Transactions != 9 || len(p.Predictions) == 0 {
		t.Fatalf("inference %+v %v", p, err)
	}
	g.nodes[4].label = "unknown"
	if _, err := trainElliptic(t.Context(), Scan{}, g); err == nil {
		t.Fatal("accepted calibration without illicit labels")
	}
}

func TestResearchHoldoutKeepsSharedClustersTogether(t *testing.T) {
	groups := []ResearchGroup{
		{ID: "1", SourceLabel: "suspicious", Nodes: []string{"A", "B"}},
		{ID: "2", SourceLabel: "licit", Nodes: []string{"B", "C", "D"}},
		{ID: "3", SourceLabel: "licit", Nodes: []string{"D", "X", "Y", "Z"}},
		{ID: "4", SourceLabel: "licit", Nodes: []string{"independent"}},
		{ID: "5", SourceLabel: "suspicious", Nodes: []string{"truncated"}, Truncated: true},
	}
	for seed := range uint32(10) {
		out := researchPartitions(groups, seed)
		if !reflect.DeepEqual(out, researchPartitions(groups, seed)) {
			t.Fatal("seed changed allocation")
		}
		locations := map[featureVector]int{}
		total := 0
		for i, rows := range out {
			for _, group := range rows {
				total++
				locations[researchFeatures(group)] = i
			}
		}
		first, second, third := researchFeatures(groups[0]), researchFeatures(groups[1]), researchFeatures(groups[2])
		if total != 4 || locations[first] != locations[second] || locations[first] != locations[third] {
			t.Fatalf("cross-partition shared clusters: %+v", out)
		}
	}
}

func TestExpandedFeaturesOnDirectedRelay(t *testing.T) {
	group := ResearchGroup{Nodes: []string{"source", "relay", "sink", "isolated"}, Edges: []TransactionEdge{
		{From: "source", To: "relay"}, {From: "relay", To: "sink"}, {From: "sink", To: "sink"},
	}}
	x := expandedFeatures(group)
	if x[0] != researchFeatures(group)[0] || x[1] != researchFeatures(group)[1] ||
		x[2] != .25 || x[3] != .25 || x[4] != .25 || x[8] != .25 || x[9] != .5 || x[10] != .5 || x[11] != 0 {
		t.Fatalf("unexpected features: %v", x)
	}
	cycle := ResearchGroup{Nodes: []string{"a", "b", "c"}, Edges: []TransactionEdge{
		{From: "a", To: "b"}, {From: "b", To: "a"}, {From: "b", To: "c"}, {From: "c", To: "a"},
	}}
	if got := expandedFeatures(cycle); got[7] != .5 || got[11] != 1 {
		t.Fatalf("reciprocity and transitivity: %v", got)
	}
}

func TestResearchQualityRejectsLegacyAndDegenerateModels(t *testing.T) {
	legacy := ModelArtifact{DatasetType: "elliptic2", Version: researchBaselineVersion}
	if err := legacy.requireResearchQuality(); !errors.Is(err, ErrModelQuality) {
		t.Fatal("legacy model was eligible", err)
	}
	m := ModelArtifact{DatasetType: "elliptic2", Version: researchVersion,
		Quality: &ModelQuality{Baseline: &ModelComparison{ROCAUC: .7}, CalibrationFeasible: true},
		Metrics: Evaluation{ROCAUC: .71, PRAUC: .68, Recall: .70, Confusion: Confusion{TP: 21, FN: 9, FP: 10, TN: 20}}}
	if err := m.requireResearchQuality(); err != nil {
		t.Fatal(err)
	}
	m.Metrics.Confusion.TN = 0
	m.Metrics.Confusion.FP = 30
	if err := m.requireResearchQuality(); !errors.Is(err, ErrModelQuality) {
		t.Fatal("all-positive operating point was eligible", err)
	}
	if _, ok := calibrate([]pair{{score: .5, positive: true}, {score: .5}}, researchMinClassRate); ok {
		t.Fatal("calibration accepted tied scores with zero specificity")
	}
}
