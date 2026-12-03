package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"fraudgraph/internal/detection"
	"fraudgraph/internal/networking"
	"fraudgraph/internal/processing"
	"fraudgraph/internal/risk"
	"fraudgraph/internal/simulator"
)

func TestAPIAndStream(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p, _ := processing.New(ctx, 2, 16, 100, nil)
	n, err := networking.Start(ctx, "127.0.0.1:0", "127.0.0.1:0", "", p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); n.Wait() }()
	mux := http.NewServeMux()
	New(ctx, p, n, simulator.New(ctx, n.ClientAddress(), ""), detection.Defaults(), risk.Defaults(), "test", "").Mount(mux)
	server := httptest.NewServer(mux)
	defer server.Close()
	call := func(method, path, body string, auth bool) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if auth {
			r.Header.Set("Authorization", "Bearer test")
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	if code := call("GET", "/api/v1/metrics", "", false).Code; code != 401 {
		t.Fatal(code)
	}
	for _, origin := range []string{"https://other.invalid", "null"} {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/simulation/reset", nil)
		r.Header.Set("Authorization", "Bearer test")
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Fatal("unexpected mutation status", w.Code)
		}
	}

	if code := call("GET", "/api/v1/transactions?limit=1000", "", true).Code; code != 400 {
		t.Fatal(code)
	}
	if code := call("POST", "/api/v1/simulation/import?format=json", `[{"truth":"cycle"}]`, true).Code; code != 400 {
		t.Fatal(code)
	}
	conn, _, err := websocket.Dial(ctx, strings.Replace(server.URL, "http:", "ws:", 1)+"/api/v1/stream", &websocket.DialOptions{Subprotocols: []string{"fg.v1", "fg.token.dGVzdA"}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	var msg struct{ Revision int }
	if err = wsjson.Read(ctx, conn, &msg); err != nil || msg.Revision != 0 {
		t.Fatal(msg, err)
	}
	g := simulator.Generator{Config: simulator.Config{Accounts: 30, Rate: 20, Seed: 42, Scenario: "cycle", StartAt: time.Now().Add(-time.Hour)}, Prefix: "test"}
	for index := range 3 {
		tx, _ := g.Next(index)
		if _, err = p.Submit(ctx, tx); err != nil {
			t.Fatal(err)
		}
	}
	if err = wsjson.Read(ctx, conn, &msg); err != nil || msg.Revision != 3 {
		t.Fatal(msg, err)
	}
	w := call("GET", "/api/v1/transactions?limit=1&offset=1", "", true)
	var result struct {
		Total int
		Items []transaction
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Total != 3 || len(result.Items) != 1 || result.Items[0].ID != "test-0000002" {
		t.Fatal(w.Body.String())
	}
	for _, path := range []string{"/api/v1/graph", "/api/v1/accounts/AC-00001/risk", "/api/v1/alerts", "/api/v1/network"} {
		if w := call("GET", path, "", true); w.Code != 200 {
			t.Fatal(path, w.Body.String())
		}
	}
	readGraph := func(params string) []transaction {
		t.Helper()
		w := call("GET", "/api/v1/graph?"+params, "", true)
		var graph struct{ Edges []transaction }
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &graph) != nil {
			t.Fatalf("unexpected graph response: %d %s", w.Code, w.Body.String())
		}
		return graph.Edges
	}
	edges := readGraph("limit=3")
	if len(edges) != 3 {
		t.Fatalf("expected three settled graph edges, got %d", len(edges))
	}
	pinned := edges[2]
	params := "transaction=" + url.QueryEscape(pinned.ID)
	if selected := readGraph("limit=1&" + params); len(selected) != 1 || selected[0].ID != pinned.ID {
		t.Fatalf("explicit transfer must occupy the first slot within the limit: %v", selected)
	}
	if selected := readGraph("limit=3&" + params); len(selected) != 3 || selected[0].ID != pinned.ID ||
		selected[1].ID == pinned.ID || selected[2].ID == pinned.ID {
		t.Fatalf("explicit transfer must appear exactly once: %v", selected)
	}
	for _, edge := range readGraph(params + "&since=" + url.QueryEscape(pinned.Timestamp.Add(time.Second).Format(time.RFC3339Nano))) {
		if edge.ID == pinned.ID {
			t.Fatal("explicit transfer bypassed the time filter")
		}
	}
	if w := call("GET", "/api/v1/graph?transaction=%2F", "", true); w.Code != http.StatusBadRequest {
		t.Fatal(w.Code, w.Body.String())
	}
	r, _, err := websocket.Dial(ctx, strings.Replace(server.URL, "http:", "ws:", 1)+"/api/v1/stream", &websocket.DialOptions{Subprotocols: []string{"fg.v1", "fg.token.dGVzdA"}, HTTPHeader: http.Header{"Origin": []string{"https://untrusted.invalid"}}})
	if r != nil {
		r.CloseNow()
		t.Fatal("cross-origin upgrade accepted")
	}
	if err == nil {
		t.Fatal("expected origin error")
	}
}
