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
		name, first, second, third string
		success                    bool
		calls                      int32
	}{
		{"allowed", `{"name":"get_risk_score","arguments":{}}`, `{"focus":"risk"}`, "", true, 1},
		{"unknown", `{"name":"run_command","arguments":{}}`, "", "", false, 0},
		{"foreign account", `{"name":"get_risk_score","arguments":{"account":"different"}}`, "", "", false, 0},
		{"fabricated output", `{"name":"get_risk_score","arguments":{}}`, `{"focus":"risk","transaction":"made-up"}`, "", false, 1},
		{"additional evidence", `{"name":"get_risk_score","arguments":{}}`, `{"focus":"risk","additional_tools":["get_detection_evidence"]}`, `{"focus":"evidence"}`, true, 2},
		{"repeated evidence", `{"name":"get_risk_score","arguments":{}}`, `{"focus":"risk","additional_tools":["get_risk_score"]}`, "", false, 1},
		{"too many additional tools", `{"name":"get_risk_score","arguments":{}}`, `{"focus":"risk","additional_tools":["get_detection_evidence","get_account_details","get_transaction_history"]}`, "", false, 1},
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
				content := tc.second
				if len(request.Messages) > 5 {
					content = tc.third
				}
				json.NewEncoder(w).Encode(map[string]any{"message": message{Role: "assistant", Content: content}})
			}))
			defer server.Close()
			a, err := New(server.URL, "test")
			if err != nil {
				t.Fatal(err)
			}
			focus, calls, err := a.Assist(context.Background(), "investigate", map[string]func() any{
				"get_risk_score":         func() any { count.Add(1); return 18 },
				"get_detection_evidence": func() any { count.Add(1); return "alert" },
			})
			if (err == nil) != tc.success || count.Load() != tc.calls {
				t.Fatal(focus, calls, err, count.Load())
			}
			if int32(len(calls)) != tc.calls || (len(calls) > 0 && (calls[0].Source != "model" || calls[0].Status != "completed" || calls[0].Evidence != 18)) {
				t.Fatal("incorrect trace", calls)
			}
			if tc.calls == 2 && (calls[1].Name != "get_detection_evidence" || calls[1].Evidence != "alert" || focus != "evidence") {
				t.Fatal(focus, calls)
			}
			if tc.success && tc.calls == 1 && focus != "risk" {
				t.Fatal(focus, calls)
			}
		})
	}
	if _, err := New("http://192.0.2.1:1234", "test"); err == nil {
		t.Fatal("accepted non-loopback origin")
	}
}
