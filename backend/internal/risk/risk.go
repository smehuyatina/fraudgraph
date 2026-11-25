package risk

import (
	"errors"
	"slices"
	"time"

	"fraudgraph/internal/detection"
	"fraudgraph/internal/graph"
	"fraudgraph/internal/models"
)

const TransactionAnomaly = "failed_activity"
const History = "prior_indicators"

type Config struct {
	Medium   int            `json:"medium"`
	High     int            `json:"high"`
	Critical int            `json:"critical"`
	Weights  map[string]int `json:"weights"`
}

func Defaults() Config {
	return Config{30, 60, 80, map[string]int{
		detection.Cycle: 32, detection.Ring: 42, detection.Mule: 39, detection.Structuring: 24, detection.Velocity: 23,
		TransactionAnomaly: 18, History: 14,
	}}
}

func (c Config) Validate() error {
	if c.Medium <= 0 || c.Medium >= c.High || c.High >= c.Critical || c.Critical > 100 {
		return errors.New("risk thresholds must increase between 1 and 100")
	}
	d := Defaults()
	for k, v := range c.Weights {
		if _, ok := d.Weights[k]; !ok || v < 0 || v > 100 {
			return errors.New("invalid risk weight")
		}
	}
	return nil
}
func (c Config) Level(points int) string {
	switch {
	case points >= c.Critical:
		return "CRITICAL"
	case points >= c.High:
		return "HIGH"
	case points >= c.Medium:
		return "MEDIUM"
	default:
		return "LOW"
	}
}

type Feature struct {
	Name        string   `json:"name"`
	Group       string   `json:"group"`
	Weight      int      `json:"weight"`
	Points      int      `json:"points"`
	EvidenceIDs []string `json:"evidence_ids,omitempty"`
	Explanation string   `json:"explanation"`
}

type Score struct {
	Points   int       `json:"points"`
	Level    string    `json:"level"`
	Features []Feature `json:"features"`
}

func Prior(g *graph.Graph, c detection.Config) []detection.Finding {
	maxWindow := max(c.CycleSeconds, c.RingSeconds, c.MuleSeconds, c.StructuringSeconds, c.VelocitySeconds)
	end := g.End.Add(-time.Duration(maxWindow) * time.Second)
	start := g.End.Add(-24 * time.Hour)
	left, _ := slices.BinarySearchFunc(g.Rows, start, func(t models.Transaction, at time.Time) int { return t.Timestamp.Compare(at) })
	right, _ := slices.BinarySearchFunc(g.Rows, end, func(t models.Transaction, at time.Time) int { return t.Timestamp.Compare(at) })
	if right <= left {
		return nil
	}
	return detection.Analyze(graph.Build(g.Rows[left:right]), c)
}

func Calculate(g *graph.Graph, current, prior []detection.Finding, c Config) map[string]Score {
	all := make(map[string][]Feature, len(g.Nodes))
	defaults := Defaults()
	weight := func(k string) int {
		if v, ok := c.Weights[k]; ok {
			return v
		}
		return defaults.Weights[k]
	}
	for _, f := range current {
		group := f.Type
		switch f.Type {
		case detection.Cycle, detection.Ring:
			group = "graph_topology"
		case detection.Structuring, detection.Velocity:
			group = "outgoing_frequency"
		}
		for _, id := range f.Accounts {
			all[id] = append(all[id], Feature{f.Type, group, weight(f.Type), 0, []string{f.ID}, f.Explanation})
		}
	}
	activeIDs := map[string]bool{}
	for _, f := range current {
		activeIDs[f.ID] = true
	}
	historical := map[string]bool{}
	for _, f := range prior {
		if activeIDs[f.ID] {
			continue
		}
		for _, id := range f.Accounts {
			historical[id] = true
		}
	}
	scores := make(map[string]Score, len(g.Nodes))
	if len(g.Rows) == 0 {
		return scores
	}
	asOf := g.Rows[len(g.Rows)-1].Timestamp
	for _, id := range g.IDs {
		features := all[id]
		n := g.Nodes[id]
		recent := g.Recent(n.History, asOf.Add(-time.Hour))
		failures, send := 0, 0
		for _, i := range recent {
			t := g.Rows[i]
			if t.Sender != id {
				continue
			}
			send++
			if t.Status == "failed" {
				failures++
			}
		}
		if send >= 12 && failures*4 >= send {
			features = append(features, Feature{TransactionAnomaly, "failed_activity", weight(TransactionAnomaly), 0, nil, "At least 25% of 12 or more recent outgoing attempts failed."})
		}
		if historical[id] {
			features = append(features, Feature{History, "history", weight(History), 0, nil, "Earlier, non-overlapping event history contained an indicator."})
		}
		slices.SortStableFunc(features, func(a, b Feature) int { return b.Weight - a.Weight })
		score := Score{Features: append([]Feature{}, features...)}
		groups := map[string]bool{}
		for i := range score.Features {
			f := &score.Features[i]
			if groups[f.Group] {
				f.Explanation += " A stronger or equal signal in this group already contributed."
				continue
			}
			groups[f.Group] = true
			f.Points = min(f.Weight, 100-score.Points)
			if f.Points < f.Weight {
				f.Explanation += " The 100-point ceiling capped this contribution."
			}
			score.Points += f.Points
		}
		score.Level = c.Level(score.Points)
		scores[id] = score
	}
	return scores
}
