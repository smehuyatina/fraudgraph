package detection

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"fraudgraph/internal/graph"
)

const (
	Cycle       = "circular_flow"
	Mule        = "rapid_intermediary"
	Structuring = "repeated_small_payments"
	Velocity    = "velocity_spike"
	Ring        = "dense_ring"
)

var Kinds = []string{Cycle, Mule, Structuring, Velocity, Ring}

type Config struct {
	CycleSeconds       int   `json:"cycle_seconds"`
	CycleDepth         int   `json:"cycle_depth"`
	StructuringSeconds int   `json:"structuring_seconds"`
	SmallPaymentMinor  int64 `json:"small_payment_minor"`
	SmallPaymentCount  int   `json:"small_payment_count"`
	MuleSeconds        int   `json:"mule_seconds"`
	VelocitySeconds    int   `json:"velocity_seconds"`
	VelocityCount      int   `json:"velocity_count"`
	RingSeconds        int   `json:"ring_seconds"`
}

func Defaults() Config { return Config{30, 5, 10, 20000, 7, 10, 4, 14, 60} }
func (c Config) Validate() error {
	if c.CycleSeconds < 1 || c.CycleSeconds > 3600 || c.CycleDepth < 2 || c.CycleDepth > 8 || c.StructuringSeconds < 1 || c.StructuringSeconds > 3600 || c.SmallPaymentMinor < 1 || c.SmallPaymentMinor > 1e12 || c.SmallPaymentCount < 3 || c.SmallPaymentCount > 100 || c.MuleSeconds < 1 || c.MuleSeconds > 3600 || c.VelocitySeconds < 1 || c.VelocitySeconds > 3600 || c.VelocityCount < 3 || c.VelocityCount > 1000 || c.RingSeconds < 1 || c.RingSeconds > 3600 {
		return errors.New("detection configuration outside supported bounds")
	}
	return nil
}

type Finding struct {
	ID           string         `json:"id"`
	Type         string         `json:"type"`
	Accounts     []string       `json:"accounts"`
	Transactions []string       `json:"transactions"`
	Evidence     map[string]any `json:"evidence"`
	DetectedAt   time.Time      `json:"detected_at"`
	Contribution int            `json:"risk_contribution"`
	Explanation  string         `json:"explanation"`
}

type collector struct {
	g      *graph.Graph
	out    []Finding
	seen   map[string]bool
	counts map[string]int
}

func (a *collector) add(kind, key string, accounts []string, edges []int, points int, evidence map[string]any, message string) {
	sum := sha256.Sum256([]byte(kind + "|" + key))
	id := hex.EncodeToString(sum[:12])
	if a.seen[id] || a.counts[kind] >= 100 {
		return
	}
	a.seen[id] = true
	a.counts[kind]++
	txs := make([]string, 0, min(len(edges), 32))
	var at time.Time
	for i, edge := range edges {
		row := a.g.Rows[edge]
		if i < 32 {
			txs = append(txs, row.ID)
		}
		if row.Timestamp.After(at) {
			at = row.Timestamp
		}
	}
	a.out = append(a.out, Finding{id, kind, slices.Clone(accounts), txs, evidence, at, points, message})
}
func Analyze(g *graph.Graph, c Config) []Finding {
	a := collector{g: g, out: []Finding{}, seen: make(map[string]bool), counts: make(map[string]int)}
	if g.End.IsZero() {
		return a.out
	}
	a.cycles(c)
	for _, id := range g.IDs {
		n := g.Nodes[id]
		a.mule(n, c)
		a.structuring(n, c)
		a.velocity(n, c)
	}
	a.rings(c)
	return a.out
}

func (a *collector) cycles(c Config) {
	g := a.g
	window := time.Duration(c.CycleSeconds) * time.Second
	cutoff := g.End.Add(-window)
	budget := 100_000
	for index := len(g.Rows) - 1; index >= 0 && budget > 0 && a.counts[Cycle] < 100; index-- {
		start := g.Rows[index]
		if start.Timestamp.Before(cutoff) {
			break
		}
		if start.Status != "settled" {
			continue
		}
		accounts := []string{start.Sender, start.Receiver}
		edges := []int{index}
		var walk func(string, time.Time)
		walk = func(node string, after time.Time) {
			if len(edges) >= c.CycleDepth || budget <= 0 {
				return
			}
			out := g.Recent(g.Nodes[node].Outgoing, after.Add(time.Nanosecond))
			for _, i := range out[:min(len(out), 24)] {
				budget--
				if budget < 0 {
					return
				}
				t := g.Rows[i]
				if t.Timestamp.Sub(start.Timestamp) > window {
					break
				}
				if t.Currency != start.Currency {
					continue
				}
				if t.Receiver == start.Sender {
					key := strings.Join(accounts, ">")
					for j := 1; j < len(accounts); j++ {
						key = min(key, strings.Join(accounts[j:], ">")+">"+strings.Join(accounts[:j], ">"))
					}
					a.add(Cycle, key, accounts, append(edges, i), 32, map[string]any{"max_hops": c.CycleDepth, "window_seconds": c.CycleSeconds, "hops": len(edges) + 1, "elapsed_ms": t.Timestamp.Sub(start.Timestamp).Milliseconds(), "currency": t.Currency}, "A chronological chain of settled transfers returned to its originating account.")
				} else if !slices.Contains(accounts, t.Receiver) {
					accounts = append(accounts, t.Receiver)
					edges = append(edges, i)
					walk(t.Receiver, t.Timestamp)
					accounts = accounts[:len(accounts)-1]
					edges = edges[:len(edges)-1]
				}
			}
		}
		walk(start.Receiver, start.Timestamp)
	}
}

func (a *collector) mule(n *graph.Account, c Config) {
	if len(n.Incoming) < 4 || len(n.Outgoing) < 4 || a.counts[Mule] >= 100 {
		return
	}
	g := a.g
	window := time.Duration(c.MuleSeconds) * time.Second
	since := g.End.Add(-window)
	before := g.Recent(n.Incoming, since)
	after := g.Recent(n.Outgoing, since)
	if len(before) < 4 || len(after) < 4 {
		return
	}
	type flow struct {
		in, out  []int
		from, to map[string]bool
		sent     int64
	}
	flows := map[string]*flow{}
	for _, i := range before {
		t := g.Rows[i]
		f := flows[t.Currency]
		if f == nil {
			f = &flow{from: map[string]bool{}, to: map[string]bool{}}
			flows[t.Currency] = f
		}
		f.in = append(f.in, i)
		f.from[t.Sender] = true
	}
	for _, i := range after {
		t := g.Rows[i]
		f := flows[t.Currency]
		if f == nil || !t.Timestamp.After(g.Rows[f.in[0]].Timestamp) {
			continue
		}
		f.out = append(f.out, i)
		f.to[t.Receiver] = true
		f.sent += t.Amount
	}
	currencies := make([]string, 0, len(flows))
	for k := range flows {
		currencies = append(currencies, k)
	}
	slices.Sort(currencies)
	for _, currency := range currencies {
		f := flows[currency]
		if len(f.from) < 4 || len(f.to) < 4 || len(f.out) == 0 {
			continue
		}
		available := int64(0)
		matched := int64(0)
		credited := int64(0)
		input := 0
		funders, recipients := map[string]bool{}, map[string]bool{}
		for _, i := range f.out {
			t := g.Rows[i]
			for input < len(f.in) && g.Rows[f.in[input]].Timestamp.Before(t.Timestamp) {
				credit := g.Rows[f.in[input]]
				funders[credit.Sender] = true
				available += credit.Amount
				credited += credit.Amount
				input++
			}
			use := min(available, t.Amount)
			if use > 0 {
				recipients[t.Receiver] = true
			}
			available -= use
			matched += use
		}
		if len(funders) < 4 || len(recipients) < 4 || credited == 0 || matched*100 < credited*70 || matched*100 < f.sent*70 {
			continue
		}
		baseline := float64(len(g.Recent(n.Outgoing, since.Add(-10*window)))-len(after)) / 10
		if float64(len(f.out)) < 2*baseline {
			continue
		}
		edges := slices.Concat(f.in[:input], f.out)
		a.add(Mule, n.ID+"|"+currency, []string{n.ID}, edges, 39, map[string]any{"currency": currency, "min_funders": 4, "min_recipients": 4, "min_matched_share_percent": 70, "min_baseline_multiplier": 2, "fan_in": len(funders), "fan_out": len(recipients), "matched_minor": matched, "credited_minor": credited, "sent_minor": f.sent, "baseline_outgoing_per_window": baseline, "window_seconds": c.MuleSeconds}, "Many counterparties funded an intermediary that rapidly forwarded comparable amounts in the same currency.")
	}
}

func (a *collector) structuring(n *graph.Account, c Config) {
	if len(n.Outgoing) < c.SmallPaymentCount || a.counts[Structuring] >= 100 {
		return
	}
	g := a.g
	window := time.Duration(c.StructuringSeconds) * time.Second
	since := g.End.Add(-window)
	out := g.Recent(n.Outgoing, since)
	history := g.Recent(n.Outgoing, since.Add(-10*window))
	type payment struct {
		edges    []int
		baseline int
		sum      int64
	}
	groups := map[string]*payment{}
	for _, i := range history {
		t := g.Rows[i]
		if t.Amount > c.SmallPaymentMinor || t.Status != "settled" {
			continue
		}
		p := groups[t.Currency]
		if p == nil {
			p = &payment{}
			groups[t.Currency] = p
		}
		if t.Timestamp.Before(since) {
			p.baseline++
			continue
		}
		p.edges = append(p.edges, i)
		p.sum += t.Amount
	}
	if len(out) < c.SmallPaymentCount {
		return
	}
	currencies := make([]string, 0, len(groups))
	for k := range groups {
		currencies = append(currencies, k)
	}
	slices.Sort(currencies)
	for _, currency := range currencies {
		p := groups[currency]
		if len(p.edges) < c.SmallPaymentCount || float64(len(p.edges)) < 2*float64(p.baseline)/10 {
			continue
		}
		a.add(Structuring, n.ID+"|"+currency, []string{n.ID}, p.edges, 24, map[string]any{"currency": currency, "min_payment_count": c.SmallPaymentCount, "min_baseline_multiplier": 2, "payment_count": len(p.edges), "total_minor": p.sum, "threshold_minor": c.SmallPaymentMinor, "baseline_per_window": float64(p.baseline) / 10, "window_seconds": c.StructuringSeconds}, "Repeated small outgoing payments exceeded the configured count and the account’s recent small-payment baseline.")
	}
}

func (a *collector) velocity(n *graph.Account, c Config) {
	if len(n.Outgoing) < c.VelocityCount || a.counts[Velocity] >= 100 {
		return
	}
	g := a.g
	window := time.Duration(c.VelocitySeconds) * time.Second
	since := g.End.Add(-window)
	out := g.Recent(n.Outgoing, since)
	if len(out) < c.VelocityCount {
		return
	}
	prior := g.Recent(n.Outgoing, since.Add(-10*window))
	var counts [10]int
	for _, i := range prior[:len(prior)-len(out)] {
		bucket := int((since.Sub(g.Rows[i].Timestamp) - time.Nanosecond) / window)
		counts[bucket]++
	}
	var mean, variance float64
	for _, count := range counts {
		mean += float64(count) / 10
	}
	for _, count := range counts {
		delta := float64(count) - mean
		variance += delta * delta / 10
	}
	delta := float64(len(out)) - mean
	if delta <= 0 || delta*delta < 9*max(1, variance) {
		return
	}
	amounts := map[string]int64{}
	for _, i := range out {
		t := g.Rows[i]
		amounts[t.Currency] += t.Amount
	}
	a.add(Velocity, n.ID, []string{n.ID}, out, 23, map[string]any{"min_event_count": c.VelocityCount, "min_standard_deviations": 3, "count": len(out), "baseline_mean": mean, "baseline_variance": variance, "outgoing_minor_by_currency": amounts, "window_seconds": c.VelocitySeconds}, "Outgoing transaction frequency exceeded the recent account baseline and the minimum event count.")
}

func (a *collector) rings(c Config) {
	g := a.g
	since := g.End.Add(-time.Duration(c.RingSeconds) * time.Second)
	for _, group := range g.SCC(since) {
		if len(group) < 4 || len(group) > 32 || a.counts[Ring] >= 100 {
			continue
		}
		member := map[string]bool{}
		for _, id := range group {
			member[id] = true
		}
		pairs := map[[2]string]bool{}
		var edges []int
		for _, id := range group {
			for _, i := range g.Recent(g.Nodes[id].Outgoing, since) {
				t := g.Rows[i]
				if member[t.Receiver] {
					pairs[[2]string{id, t.Receiver}] = true
					edges = append(edges, i)
				}
			}
		}
		density := float64(len(pairs)) / float64(len(group)*(len(group)-1))
		if density < .55 {
			continue
		}
		slices.Sort(edges)
		a.add(Ring, strings.Join(group, "|"), group, edges, 42, map[string]any{"min_group_size": 4, "max_group_size": 32, "min_density_percent": 55, "accounts": len(group), "unique_directed_pairs": len(pairs), "density": density, "window_seconds": c.RingSeconds}, fmt.Sprintf("The %d mutually reachable accounts exchanged funds across %.0f%% of possible directed pairs.", len(group), density*100))
	}
}
