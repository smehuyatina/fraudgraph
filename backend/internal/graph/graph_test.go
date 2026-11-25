package graph

import (
	"math"
	"slices"
	"testing"

	"fraudgraph/internal/models"
)

func TestGraph(t *testing.T) {
	g := Build([]models.Transaction{{Sender: "a", Receiver: "b", Status: "settled"}, {Sender: "b", Receiver: "a", Status: "settled"}, {Sender: "b", Receiver: "c", Status: "settled"}, {Sender: "c", Receiver: "a", Status: "failed"}, {Sender: "d", Receiver: "e", Status: "settled"}})
	if len(g.Nodes["c"].Outgoing) != 0 || len(g.Nodes["c"].History) != 2 || g.Degree("b") != .5 {
		t.Fatal("edge semantics")
	}
	groups := g.SCC(g.End)
	if len(groups) != 4 || !slices.ContainsFunc(groups, func(group []string) bool { return slices.Equal(group, []string{"a", "b"}) }) {
		t.Fatal(groups)
	}
	pr := g.PageRank()
	sum := 0.0
	for _, score := range pr {
		sum += score
	}
	if math.Abs(sum-1) > 1e-9 || pr["e"] <= pr["d"] {
		t.Fatal(pr)
	}
	labels := g.Communities()
	if labels["d"] != labels["e"] || labels["a"] == labels["d"] {
		t.Fatal(labels)
	}
}
