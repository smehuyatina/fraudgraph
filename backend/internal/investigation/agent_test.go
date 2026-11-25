package investigation

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestScopedTools(t *testing.T) {
	for _, tc := range []struct {
		name, first, second string
		success             bool
		calls               int32
	}{
		{"allowed", `{"name":"get_risk_score","arguments":{}}`, `{"focus":"risk"}`, true, 1},
		{"unknown", `{"name":"run_command","arguments":{}}`, "", false, 0},
		{"foreign account", `{"name":"get_risk_score","arguments":{"account":"different"}}`, "", false, 0},
		{"fabricated output", `{"name":"get_risk_score","arguments":{}}`, `{"focus":"risk","transaction":"made-up"}`, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var count atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/api/tags" {
					w.Write([]byte(`{"models":[{"name":"test:latest","size":20000000}]}`))
					return
				}
				var request struct{ Messages []message }
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Error(err)
					return
				}
				if len(request.Messages) == 2 {
					var prompt map[string]string
					if err := json.Unmarshal([]byte(request.Messages[1].Content), &prompt); err != nil || len(prompt) != 1 || prompt["question"] != "investigate" {
						t.Errorf("unexpected tool selection input: %v, %v", prompt, err)
					}
					w.Write([]byte(`{"message":{"tool_calls":[{"function":` + tc.first + `}]}}`))
					return
				}
				json.NewEncoder(w).Encode(map[string]any{"message": message{Role: "assistant", Content: tc.second}})
			}))
			defer server.Close()
			a, err := New(server.URL, "test")
			if err != nil {
				t.Fatal(err)
			}
			focus, calls, err := a.Assist(context.Background(), "investigate", map[string]func() any{
				"get_risk_score": func() any { count.Add(1); return 18 },
			})
			if (err == nil) != tc.success || count.Load() != tc.calls {
				t.Fatal(focus, calls, err, count.Load())
			}
			if tc.success && (focus != "risk" || len(calls) != 1 || calls[0].Evidence != 18) {
				t.Fatal(focus, calls)
			}
		})
	}
	if _, err := New("http://192.0.2.1:1234", "test"); err == nil {
		t.Fatal("accepted non-loopback origin")
	}
}
