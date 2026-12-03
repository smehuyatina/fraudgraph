package chainabuse

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestApprovedRequestAndPersistentBudget(t *testing.T) {
	root := t.TempDir()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		user, key, _ := r.BasicAuth()
		if user != "test-key" || key != user || r.URL.Query().Get("chain") != "ETH" ||
			r.URL.Query().Get("includePrivate") != "false" {
			t.Error("unexpected provider request")
		}
		w.Write([]byte(`{"count":2,"reports":[{"id":"public","checked":true},{"id":"private","isPrivate":true}]}`))
	}))
	defer server.Close()
	open := func() *Client {
		c, err := Open("test-key", root, 1)
		if err != nil {
			t.Fatal(err)
		}
		c.endpoint = server.URL
		return c
	}
	c := open()
	input := Address{"ethereum", "0x0000000000000000000000000000000000000001"}
	preview, err := c.Preview(input)
	if err != nil || preview.Approval == "" || calls.Load() != 0 {
		t.Fatalf("preview %+v %v", preview, err)
	}
	wrong := Address{"ETH", "0x0000000000000000000000000000000000000002"}
	if _, err := c.Screen(t.Context(), wrong, preview.Approval); !errors.Is(err, ErrApproval) || calls.Load() != 0 {
		t.Fatal("approval could be reused for another address", err)
	}
	result, err := c.Screen(t.Context(), input, preview.Approval)
	if err != nil || len(result.Reports) != 1 || result.Reports[0].ID != "public" || calls.Load() != 1 {
		t.Fatalf("screen %+v %v", result, err)
	}
	if _, err := c.Screen(t.Context(), input, preview.Approval); !errors.Is(err, ErrApproval) || calls.Load() != 1 {
		t.Fatal("approval was accepted twice", err)
	}
	preview, err = open().Preview(input)
	if err != nil || preview.Approval != "" || preview.Quota.Used != 1 {
		t.Fatalf("persisted quota %+v %v", preview, err)
	}
}

func TestProviderThrottleAndAddressValidation(t *testing.T) {
	if _, err := Normalize(Address{"BTC", "12QeMLzSrB8XH8FvEzPMVoRxVAzTr5XM2y"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Normalize(Address{"BTC", "12QeMLzSrB8XH8FvEzPMVoRxVAzTr5XM2z"}); !errors.Is(err, ErrAddress) {
		t.Fatal("bad Bitcoin checksum accepted", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	c, err := Open("test", t.TempDir(), 2)
	if err != nil {
		t.Fatal(err)
	}
	c.endpoint = server.URL
	input := Address{"BTC", "12QeMLzSrB8XH8FvEzPMVoRxVAzTr5XM2y"}
	preview, err := c.Preview(input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Screen(t.Context(), input, preview.Approval); !errors.Is(err, ErrQuota) {
		t.Fatal("provider throttle not recognized", err)
	}
	preview, err = c.Preview(input)
	if err != nil || preview.Approval != "" || preview.Quota.BlockedUntil.IsZero() {
		t.Fatalf("cooldown %+v %v", preview, err)
	}
}
