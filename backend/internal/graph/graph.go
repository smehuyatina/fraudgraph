package graph

import (
	"cmp"
	"slices"
	"time"

	"fraudgraph/internal/models"
)

type Account struct {
	ID       string              `json:"id"`
	Incoming []int               `json:"-"`
	Outgoing []int               `json:"-"`
	History  []int               `json:"-"`
	Peers    map[string]struct{} `json:"-"`
}

type Graph struct {
	Rows  []models.Transaction
	Nodes map[string]*Account
	IDs   []string
	End   time.Time
}

func Build(rows []models.Transaction) *Graph {
	g := &Graph{Rows: slices.Clone(rows), Nodes: make(map[string]*Account)}
	slices.SortFunc(g.Rows, func(a, b models.Transaction) int {
		if c := a.Timestamp.Compare(b.Timestamp); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	for index, t := range g.Rows {
		sender, receiver := g.node(t.Sender), g.node(t.Receiver)
		sender.History = append(sender.History, index)
		receiver.History = append(receiver.History, index)
		if t.Status != "settled" {
			continue
		}
		sender.Peers[t.Receiver] = struct{}{}
		receiver.Peers[t.Sender] = struct{}{}
		sender.Outgoing = append(sender.Outgoing, index)
		receiver.Incoming = append(receiver.Incoming, index)
		g.End = t.Timestamp
	}
	slices.Sort(g.IDs)
	return g
}

func (g *Graph) node(id string) *Account {
	n := g.Nodes[id]
	if n == nil {
		n = &Account{ID: id, Peers: make(map[string]struct{})}
		g.Nodes[id] = n
		g.IDs = append(g.IDs, id)
	}
	return n
}

func (g *Graph) Recent(edges []int, since time.Time) []int {
	index, _ := slices.BinarySearchFunc(edges, since, func(index int, since time.Time) int { return g.Rows[index].Timestamp.Compare(since) })
	for index > 0 && !g.Rows[edges[index-1]].Timestamp.Before(since) {
		index--
	}
	return edges[index:]
}

func (g *Graph) SCC(since time.Time) [][]string {
	visited := make(map[string]bool, len(g.Nodes))
	order := make([]string, 0, len(g.Nodes))
	var visit func(string)
	visit = func(id string) {
		if visited[id] {
			return
		}
		visited[id] = true
		for _, edge := range g.Recent(g.Nodes[id].Outgoing, since) {
			visit(g.Rows[edge].Receiver)
		}
		order = append(order, id)
	}
	for _, id := range g.IDs {
		visit(id)
	}
	clear(visited)
	var groups [][]string
	var collect func(string, *[]string)
	collect = func(id string, group *[]string) {
		if visited[id] {
			return
		}
		visited[id] = true
		*group = append(*group, id)
		for _, edge := range g.Recent(g.Nodes[id].Incoming, since) {
			collect(g.Rows[edge].Sender, group)
		}
	}
	for i := len(order) - 1; i >= 0; i-- {
		if visited[order[i]] {
			continue
		}
		var group []string
		collect(order[i], &group)
		slices.Sort(group)
		groups = append(groups, group)
	}
	return groups
}

// Communities uses deterministic label propagation over unique settled counterparties.
func (g *Graph) Communities() map[string]string {
	labels := make(map[string]string, len(g.Nodes))
	counts := make(map[string]int)
	for _, id := range g.IDs {
		labels[id] = id
	}
	for range 8 {
		changed := false
		for _, id := range g.IDs {
			clear(counts)
			for peer := range g.Nodes[id].Peers {
				counts[labels[peer]]++
			}
			best, score := labels[id], counts[labels[id]]
			for label, count := range counts {
				if count > score || (count == score && label < best) {
					best, score = label, count
				}
			}
			if best != labels[id] {
				labels[id] = best
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	return labels
}

func (g *Graph) PageRank() map[string]float64 {
	scores := make(map[string]float64, len(g.Nodes))
	if len(g.Nodes) == 0 {
		return scores
	}
	count := float64(len(g.Nodes))
	for _, id := range g.IDs {
		scores[id] = 1 / count
	}
	const damping = .85
	for range 20 {
		var sink float64
		for _, id := range g.IDs {
			if len(g.Nodes[id].Outgoing) == 0 {
				sink += scores[id]
			}
		}
		next := make(map[string]float64, len(g.Nodes))
		for _, id := range g.IDs {
			next[id] = (1 - damping + damping*sink) / count
		}
		for _, id := range g.IDs {
			edges := g.Nodes[id].Outgoing
			if len(edges) == 0 {
				continue
			}
			share := damping * scores[id] / float64(len(edges))
			for _, edge := range edges {
				next[g.Rows[edge].Receiver] += share
			}
		}
		scores = next
	}
	return scores
}

func (g *Graph) Degree(id string) float64 {
	if len(g.Nodes) < 2 || g.Nodes[id] == nil {
		return 0
	}
	return float64(len(g.Nodes[id].Peers)) / float64(len(g.Nodes)-1)
}
