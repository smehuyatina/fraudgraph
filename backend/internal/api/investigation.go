package api

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"fraudgraph/internal/detection"
	"fraudgraph/internal/investigation"
)

func (s *Server) EnableInvestigations(a *investigation.Agent) { s.agent = a }

func (s *Server) investigation(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Account  string `json:"account_id"`
		Question string `json:"question,omitempty"`
		AI       bool   `json:"use_ai,omitempty"`
	}
	if !read(w, r, 4096, &input) {
		return
	}
	if len(input.Question) > 512 {
		fail(w, 400, "investigation question exceeds 512 bytes")
		return
	}
	in := s.snapshot()
	node := in.graph.Nodes[input.Account]
	if node == nil {
		fail(w, 404, "account not found")
		return
	}
	profile := in.account(input.Account)
	findings := append([]detection.Finding{}, in.byAccount[input.Account]...)
	findings = findings[:min(12, len(findings))]
	peers := make([]string, 0, len(node.Peers))
	for peer := range node.Peers {
		peers = append(peers, peer)
	}
	slices.Sort(peers)
	recent := func() any {
		rows := make([]map[string]any, 0, 12)
		for i := len(node.History) - 1; i >= max(0, len(node.History)-12); i-- {
			t := in.graph.Rows[node.History[i]]
			rows = append(rows, map[string]any{"id": t.ID, "sender": t.Sender, "receiver": t.Receiver, "timestamp": t.Timestamp, "currency": t.Currency, "amount_minor": t.Amount, "status": t.Status})
		}
		return rows
	}
	risk := func() any {
		summary := make([]map[string]any, 0, min(12, len(profile.Risk.Features)))
		for _, f := range profile.Risk.Features[:min(12, len(profile.Risk.Features))] {
			summary = append(summary, map[string]any{"name": f.Name, "points": f.Points, "evidence_ids": f.EvidenceIDs})
		}
		return map[string]any{"points": profile.Risk.Points, "band": profile.Risk.Level, "contributions": summary}
	}
	evidence := func() any {
		out := make([]map[string]any, 0, len(findings))
		for _, f := range findings {
			out = append(out, map[string]any{"id": f.ID, "type": f.Type, "transaction_ids": f.Transactions[:min(len(f.Transactions), 10)], "description": f.Explanation})
		}
		return out
	}
	summary := func(focus string) string {
		riskLine := fmt.Sprintf("Account %s has a heuristic score of %d/100 (%s).", input.Account, profile.Risk.Points, profile.Risk.Level)
		activity := fmt.Sprintf("The settled graph records %d incoming and %d outgoing entries across %d counterparties.", profile.Incoming, profile.Outgoing, profile.Peers)
		indicators := fmt.Sprintf("The current analysis found %d indicators for this account.", len(in.byAccount[input.Account]))
		if len(findings) > 0 {
			current := findings[0]
			indicators += " The latest is " + strings.ReplaceAll(current.Type, "_", " ") + " (" + current.ID + "). " + current.Explanation
		}
		switch focus {
		case "transactions", "relationships":
			return activity + " " + indicators + " " + riskLine
		case "evidence":
			return indicators + " " + riskLine + " " + activity
		default:
			return riskLine + " " + indicators + " " + activity
		}
	}
	tools := map[string]func() any{
		"get_account_details": func() any {
			return map[string]any{"id": profile.ID, "incoming": profile.Incoming, "outgoing": profile.Outgoing, "counterparties": profile.Peers}
		},
		"get_transaction_history": recent,
		"get_related_accounts":    func() any { return peers[:min(30, len(peers))] },
		"analyze_transaction_graph": func() any {
			return map[string]any{"account": node.ID, "degree": in.graph.Degree(node.ID), "recent_edges": recent()}
		},
		"get_risk_score":         risk,
		"get_detection_evidence": evidence,
		"compare_account_behavior": func() any {
			var outgoing int
			for _, peer := range peers[:min(30, len(peers))] {
				outgoing += len(in.graph.Nodes[peer].Outgoing)
			}
			return map[string]any{"account_outgoing": profile.Outgoing, "peer_sample": min(30, len(peers)), "mean_sampled_outgoing": float64(outgoing) / float64(max(1, min(30, len(peers))))}
		},
		"generate_investigation_report": func() any { return summary("evidence") },
	}
	focus, mode := "risk", "deterministic"
	limitations := []string{"Legitimate payment routing, refunds and payout batches may produce similar timing or connectivity.", "Review transaction purpose and corroborating evidence before reaching a conclusion."}
	calls := []investigation.Call{}
	if input.AI {
		if s.agent != nil {
			emphasis, trace, err := s.agent.Assist(r.Context(), input.Question, tools)
			calls = append(calls, trace...)
			if err == nil {
				mode, focus = "ollama_assisted", emphasis
			}
		}
		if mode != "ollama_assisted" {
			limitations = append(limitations, "Local AI was unavailable or returned an invalid response. The report uses the application’s rules.")
		}
	}
	if mode == "deterministic" {
		for _, name := range []string{"get_risk_score", "get_detection_evidence"} {
			calls = append(calls, investigation.Call{Name: name, Source: "report", Status: "completed", Evidence: tools[name]()})
		}
	}
	write(w, 200, map[string]any{"mode": mode, "account": profile, "evidence": findings, "summary": summary(focus), "tool_calls": calls, "limitations": limitations})
}
