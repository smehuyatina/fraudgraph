package api

import (
	"cmp"
	"slices"
	"sync"
	"time"

	"fraudgraph/internal/detection"
	"fraudgraph/internal/graph"
	"fraudgraph/internal/models"
	"fraudgraph/internal/risk"
)

type account struct {
	ID       string     `json:"id"`
	Risk     risk.Score `json:"risk"`
	Incoming int        `json:"incoming"`
	Outgoing int        `json:"outgoing"`
	Peers    int        `json:"counterparties"`
}
type snapshot struct {
	revision  uint64
	graph     *graph.Graph
	findings  []detection.Finding
	byAccount map[string][]detection.Finding
	byTx      map[string][]string
	scores    map[string]risk.Score
	rows      map[string]models.Transaction
	metrics   metrics
	lazy      sync.Once
	community map[string]string
	pagerank  map[string]float64
}

type bin struct {
	Time         time.Time `json:"time"`
	Transactions int       `json:"transactions"`
	Flagged      int       `json:"flagged"`
}
type metrics struct {
	Total      int              `json:"total_transactions"`
	Volumes    map[string]int64 `json:"volume_minor_by_currency"`
	Active     int              `json:"active_accounts"`
	Suspicious int              `json:"suspicious_accounts"`
	Critical   int              `json:"critical_alerts"`
	Risk       map[string]int   `json:"risk_distribution"`
	Timeline   []bin            `json:"timeline"`
}

func (s *Server) snapshot() *snapshot {
	s.snapMu.Lock()
	defer s.snapMu.Unlock()
	if s.snap != nil && s.snap.revision == s.processor.Revision() {
		return s.snap
	}
	rows, rev := s.processor.Snapshot()
	g := graph.Build(rows)
	fd := detection.Analyze(g, s.detect)
	for i := range fd {
		if weight, ok := s.risk.Weights[fd[i].Type]; ok {
			fd[i].Contribution = weight
		}
	}
	slices.SortFunc(fd, func(a, b detection.Finding) int {
		if result := b.DetectedAt.Compare(a.DetectedAt); result != 0 {
			return result
		}
		return cmp.Compare(a.ID, b.ID)
	})
	r := risk.Calculate(g, fd, risk.Prior(g, s.detect), s.risk)
	in := &snapshot{revision: rev, graph: g, findings: fd, scores: r, byAccount: make(map[string][]detection.Finding), byTx: make(map[string][]string), rows: make(map[string]models.Transaction, len(rows))}
	for _, f := range fd {
		for _, id := range f.Accounts {
			in.byAccount[id] = append(in.byAccount[id], f)
		}
		for _, id := range f.Transactions {
			in.byTx[id] = append(in.byTx[id], f.ID)
		}
	}
	m := metrics{Total: len(rows), Active: len(g.Nodes), Volumes: map[string]int64{}, Risk: map[string]int{"LOW": 0, "MEDIUM": 0, "HIGH": 0, "CRITICAL": 0}, Timeline: []bin{}}
	for _, score := range r {
		m.Risk[score.Level]++
		if score.Level != "LOW" {
			m.Suspicious++
		}
	}
	for _, f := range fd {
		if slices.ContainsFunc(f.Accounts, func(id string) bool { return r[id].Level == "CRITICAL" }) {
			m.Critical++
		}
	}
	if len(g.Rows) > 0 {
		first, last := g.Rows[0].Timestamp, g.Rows[len(g.Rows)-1].Timestamp
		width := max(time.Second, last.Sub(first)/24+time.Nanosecond)
		for _, t := range g.Rows {
			in.rows[t.ID] = t
			if t.Status == "settled" {
				m.Volumes[t.Currency] += t.Amount
			}
			index := min(23, int(t.Timestamp.Sub(first)/width))
			for len(m.Timeline) <= index {
				m.Timeline = append(m.Timeline, bin{Time: first.Add(time.Duration(len(m.Timeline)) * width)})
			}
			m.Timeline[index].Transactions++
			if len(in.byTx[t.ID]) > 0 {
				m.Timeline[index].Flagged++
			}
		}
	}
	in.metrics = m
	s.snap = in
	return in
}
func (s *snapshot) account(id string) account {
	n := s.graph.Nodes[id]
	return account{id, s.scores[id], len(n.Incoming), len(n.Outgoing), len(n.Peers)}
}
