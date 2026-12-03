package detection

import (
	"testing"
	"time"

	"fraudgraph/internal/graph"
	"fraudgraph/internal/models"
	"fraudgraph/internal/simulator"
)

func TestSyntheticSignals(t *testing.T) {
	for _, tc := range []struct{ scenario, kind, threshold string }{{"cycle", Cycle, "max_hops"}, {"mule", Mule, "min_matched_share_percent"}, {"structuring", Structuring, "min_payment_count"}, {"velocity", Velocity, "min_event_count"}, {"ring", Ring, "min_density_percent"}} {
		t.Run(tc.scenario, func(t *testing.T) {
			g := simulator.Generator{Config: simulator.Config{Accounts: 128, Rate: 20, Seed: 42, Scenario: tc.scenario, StartAt: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}, Prefix: "test"}
			var rows []models.Transaction
			for i := range 40 {
				tx, _ := g.Next(i)
				rows = append(rows, tx)
			}
			for _, f := range Analyze(graph.Build(rows), Defaults()) {
				if f.Type == tc.kind && len(f.Transactions) > 0 && len(f.Accounts) > 0 && !f.DetectedAt.IsZero() && f.Contribution > 0 && f.Evidence[tc.threshold] != nil {
					return
				}
			}
			t.Fatal("missing", tc.kind)
		})
	}
}

func TestCycleChronologyAndSuppression(t *testing.T) {
	base := time.Now()
	tx := func(id, a, b string, offset int) models.Transaction {
		return models.Transaction{ID: id, Sender: a, Receiver: b, Currency: "USD", Status: "settled", Timestamp: base.Add(time.Duration(offset) * time.Second)}
	}
	rows := []models.Transaction{tx("1", "a", "b", 0), tx("2", "b", "c", 2), tx("3", "c", "a", 1)}
	for _, f := range Analyze(graph.Build(rows), Defaults()) {
		if f.Type == Cycle {
			t.Fatal("accepted non-chronological cycle")
		}
	}
	rows = append(rows, tx("4", "c", "a", 3), tx("5", "a", "b", 4), tx("6", "b", "c", 5))
	count := 0
	for _, f := range Analyze(graph.Build(rows), Defaults()) {
		if f.Type == Cycle {
			count++
		}
	}
	if count != 1 {
		t.Fatal(count)
	}
}
