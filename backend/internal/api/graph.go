package api

import (
	"net/http"
	"strconv"
	"time"

	"fraudgraph/internal/models"
)

func (s *Server) graph(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	take := 120
	if raw := q.Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 400 {
			fail(w, 400, "graph limit must be 1–400")
			return
		}
		take = value
	}
	var since, until time.Time
	for name, at := range map[string]*time.Time{"since": &since, "until": &until} {
		if raw := q.Get(name); raw != "" {
			value, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				fail(w, 400, "invalid graph time")
				return
			}
			*at = value
		}
	}
	if !since.IsZero() && !until.IsZero() && until.Before(since) {
		fail(w, 400, "invalid graph time range")
		return
	}
	in := s.snapshot()
	id := q.Get("account")
	requestedTransfer := q.Get("transaction")
	if requestedTransfer != "" && !models.ValidID(requestedTransfer) {
		fail(w, 400, "invalid graph transaction ID")
		return
	}
	if id != "" && in.graph.Nodes[id] == nil {
		fail(w, 404, "account not found")
		return
	}
	in.lazy.Do(func() { in.community = in.graph.Communities(); in.pagerank = in.graph.PageRank() })
	type node struct {
		account
		Community string  `json:"community"`
		Degree    float64 `json:"degree"`
		PageRank  float64 `json:"page_rank"`
	}
	nodes := []node{}
	edges := []transaction{}
	seen := map[string]bool{}
	add := func(id string) {
		if seen[id] {
			return
		}
		seen[id] = true
		nodes = append(nodes, node{in.account(id), in.community[id], in.graph.Degree(id), in.pagerank[id]})
	}
	if id != "" {
		add(id)
	}
	visible := func(t models.Transaction) bool {
		return t.Status == "settled" &&
			(since.IsZero() || !t.Timestamp.Before(since)) &&
			(until.IsZero() || !t.Timestamp.After(until)) &&
			(id == "" || t.Sender == id || t.Receiver == id)
	}
	appendEdge := func(t models.Transaction) {
		add(t.Sender)
		add(t.Receiver)
		edges = append(edges, in.transaction(t))
	}
	if t, ok := in.rows[requestedTransfer]; ok && visible(t) {
		appendEdge(t)
	}
	// Prioritize evidence so an unfiltered overview surfaces current indicators.
	for _, flagged := range []bool{true, false} {
		for index := len(in.graph.Rows) - 1; index >= 0 && len(edges) < take; index-- {
			t := in.graph.Rows[index]
			if t.ID == requestedTransfer || (len(in.byTx[t.ID]) > 0) != flagged || !visible(t) {
				continue
			}
			appendEdge(t)
		}
	}
	write(w, 200, map[string]any{"nodes": nodes, "edges": edges, "total_accounts": len(in.graph.Nodes), "revision": in.revision, "as_of": in.graph.End})
}
