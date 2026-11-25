package detection

import (
	"fmt"
	"testing"
	"time"

	"fraudgraph/internal/graph"
	"fraudgraph/internal/models"
	"fraudgraph/internal/simulator"
)

func referenceRows(count int) []models.Transaction {
	g := simulator.Generator{Config: simulator.Config{Accounts: 2000, Rate: 50, Seed: 42, Scenario: "mixed", StartAt: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}, Prefix: "bench"}
	rows := make([]models.Transaction, count)
	for i := range rows {
		rows[i], _ = g.Next(i)
	}
	return rows
}

func BenchmarkGraphConstruction(b *testing.B) {
	for _, n := range []int{1000, 10000, 50000} {
		rows := referenceRows(n)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				graph.Build(rows)
			}
		})
	}
}
func BenchmarkDetections(b *testing.B) {
	for _, n := range []int{1000, 10000, 50000} {
		g := graph.Build(referenceRows(n))
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			c := Defaults()
			for b.Loop() {
				Analyze(g, c)
			}
		})
	}
}
