package datasets

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
)

var baseResearchFeatures = []string{"log1p cluster count", "directed edge density excluding self-loops"}

var expandedResearchFeatures = append(append([]string{}, baseResearchFeatures...),
	"source fraction", "sink fraction", "relay fraction", "merge fraction", "split fraction",
	"reciprocal edge fraction", "isolated cluster fraction", "maximum incoming share",
	"maximum outgoing share", "undirected transitivity")

func researchFeatures(group ResearchGroup) featureVector {
	edges := 0
	for _, edge := range group.Edges {
		if edge.From != edge.To {
			edges++
		}
	}
	return featureVector{math.Log1p(float64(len(group.Nodes))), ratio(edges, len(group.Nodes)*(len(group.Nodes)-1))}
}

func expandedFeatures(group ResearchGroup) featureVector {
	n := len(group.Nodes)
	index := make(map[string]int, n)
	for i, node := range group.Nodes {
		index[node] = i
	}
	in, out := make([]int, n), make([]int, n)
	neighbors := make([][]int, n)
	directed := make(map[[2]int]bool, len(group.Edges))
	undirected := make(map[[2]int]bool, len(group.Edges))
	for _, edge := range group.Edges {
		from, to := index[edge.From], index[edge.To]
		if from == to {
			continue
		}
		directed[[2]int{from, to}] = true
		in[to]++
		out[from]++
		pair := [2]int{min(from, to), max(from, to)}
		if !undirected[pair] {
			undirected[pair] = true
			neighbors[from] = append(neighbors[from], to)
			neighbors[to] = append(neighbors[to], from)
		}
	}
	var sources, sinks, relays, merges, splits, isolates, maxIn, maxOut int
	for i := range in {
		switch {
		case in[i] == 0 && out[i] == 0:
			isolates++
		case in[i] == 0:
			sources++
		case out[i] == 0:
			sinks++
		case in[i] == 1 && out[i] == 1:
			relays++
		}
		if in[i] >= 2 {
			merges++
		}
		if out[i] >= 2 {
			splits++
		}
		maxIn, maxOut = max(maxIn, in[i]), max(maxOut, out[i])
	}
	reciprocal, closed, wedges := 0, 0, 0
	for edge := range directed {
		if directed[[2]int{edge[1], edge[0]}] {
			reciprocal++
		}
	}
	for _, adjacent := range neighbors {
		for i, u := range adjacent {
			for _, v := range adjacent[i+1:] {
				wedges++
				if undirected[[2]int{min(u, v), max(u, v)}] {
					closed++
				}
			}
		}
	}
	m := len(directed)
	return featureVector{math.Log1p(float64(n)), ratio(m, n*(n-1)), ratio(sources, n), ratio(sinks, n), ratio(relays, n),
		ratio(merges, n), ratio(splits, n), ratio(reciprocal, m), ratio(isolates, n), ratio(maxIn, m), ratio(maxOut, m), ratio(closed, wedges)}
}

func researchPartitions(groups []ResearchGroup, seed uint32) [3][]ResearchGroup {
	parent := make([]int, len(groups))
	for i := range parent {
		parent[i] = i
	}
	root := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	clusters := map[string]int{}
	for i, group := range groups {
		if group.Truncated || group.SourceLabel == "unknown" {
			continue
		}
		for _, node := range group.Nodes {
			if prior, ok := clusters[node]; ok {
				parent[root(i)] = root(prior)
			} else {
				clusters[node] = i
			}
		}
	}
	var splits [3][]ResearchGroup
	partition := map[int]int{}
	rng := rand.New(rand.NewPCG(uint64(seed), 123))
	for i, group := range groups {
		if group.Truncated || group.SourceLabel == "unknown" {
			continue
		}
		groupRoot := root(i)
		assign, ok := partition[groupRoot]
		if !ok {
			switch roll := rng.IntN(10); {
			case roll < 6:
				assign = 0
			case roll < 8:
				assign = 1
			default:
				assign = 2
			}
			partition[groupRoot] = assign
		}
		splits[assign] = append(splits[assign], group)
	}
	return splits
}

func trainResearch(ctx context.Context, job Scan, report *ResearchSummary) (*ModelArtifact, error) {
	splits := researchPartitions(report.Components, report.Options.Seed)
	fit := func(m *ModelArtifact, extract func(ResearchGroup) featureVector) (*ModelArtifact, error) {
		var rows [3][]observation
		for i, groups := range splits {
			rows[i] = make([]observation, 0, len(groups))
			for _, group := range groups {
				rows[i] = append(rows[i], observation{label: group.SourceLabel, x: extract(group)})
			}
		}
		return fitModel(ctx, m, rows[0], rows[0], rows[1], rows[2], 5)
	}
	base, err := fit(&ModelArtifact{Version: researchBaselineVersion, Features: baseResearchFeatures}, researchFeatures)
	if err != nil {
		return nil, err
	}
	m := &ModelArtifact{ID: job.ID, EdgeSource: report.EdgeSource, Version: researchVersion, DatasetType: "elliptic2", TrainingSHA: job.DatasetSHA256,
		Features: expandedResearchFeatures,
		Limits: []string{"Research baseline using a stratified label sample and the supplied edges only.",
			"Components connected by shared cluster IDs remain in the same partition.",
			"Truncated components and unknown labels are excluded. Sample metrics do not estimate performance at the original class prevalence."}}
	m, err = fit(m, expandedFeatures)
	if err != nil {
		return nil, err
	}
	m.Quality.Baseline = &ModelComparison{Version: base.Version, ROCAUC: base.Metrics.ROCAUC, PRAUC: base.Metrics.PRAUC, F1: base.Metrics.F1,
		Recall: base.Metrics.Recall, Specificity: base.Metrics.specificity()}
	m.Quality = m.withQuality().Quality
	return m, nil
}

func scoreResearch(ctx context.Context, m *ModelArtifact, report *ResearchSummary) (*Inference, error) {
	if err := m.requireResearchQuality(); err != nil {
		return nil, err
	}
	if m.EdgeSource != report.EdgeSource {
		return nil, errors.New("Elliptic2 model and dataset use different edge sources.")
	}
	out := &Inference{ModelID: m.ID, Version: m.Version, Threshold: m.Threshold, Predictions: []Prediction{}}
	for _, group := range report.Components {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if group.Truncated {
			continue
		}
		score := m.probability(expandedFeatures(group))
		out.Components++
		if score >= m.Threshold {
			out.Indicators++
		}
		out.Predictions = append(out.Predictions, Prediction{ComponentID: group.ID, Score: score, Indicator: score >= m.Threshold})
	}
	if out.Components == 0 {
		return nil, errors.New("No complete Elliptic2 subgraphs are available for inference.")
	}
	return out, nil
}
