package risk

import (
	"testing"

	"fraudgraph/internal/detection"
	"fraudgraph/internal/graph"
	"fraudgraph/internal/models"
)

func TestContributionsAndThresholds(t *testing.T) {
	g := graph.Build([]models.Transaction{{Sender: "a", Receiver: "b", Status: "settled"}})
	findings := []detection.Finding{
		{ID: "first", Type: detection.Ring, Accounts: []string{"a"}},
		{ID: "second", Type: detection.Cycle, Accounts: []string{"a"}},
		{ID: "third", Type: detection.Mule, Accounts: []string{"a"}},
	}
	c := Defaults()
	score := Calculate(g, findings, nil, c)["a"]
	if score.Points != 81 || score.Level != "CRITICAL" || score.Features[2].Points != 0 {
		t.Fatal(score)
	}
	c.Weights[detection.Mule] = 10
	score = Calculate(g, findings, nil, c)["a"]
	if score.Points != 52 || score.Level != "MEDIUM" {
		t.Fatal(score)
	}
}
