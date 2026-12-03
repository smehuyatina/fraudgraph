package networking

import (
	"bytes"
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"fraudgraph/internal/models"
	"fraudgraph/internal/processing"
)

func TestSocketProtocols(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p, _ := processing.New(ctx, 2, 16, 16, nil)
	n, err := Start(ctx, "127.0.0.1:0", "127.0.0.1:0", "secret", p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); n.Wait() }()
	c, err := net.Dial("tcp", n.TCP.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	tx := models.Transaction{ID: "tx", Sender: "a", Receiver: "b", Amount: 100, Currency: "USD", Timestamp: time.Now(), Type: "transfer", SourceCountry: "US", DestinationCountry: "US", DeviceID: "d", Status: "settled"}
	for _, test := range []struct{ token, status string }{{"", "rejected"}, {"secret", "accepted"}, {"secret", "duplicate"}} {
		if err := WriteFrame(c, Envelope{test.token, tx}); err != nil {
			t.Fatal(err)
		}
		raw, err := ReadFrame(c)
		var r processing.Result
		if err != nil || models.Decode(bytes.NewReader(raw), &r) != nil || r.Status != test.status {
			t.Fatalf("%s %v", raw, err)
		}
	}
	c.Write([]byte{0, 0, 64, 0})
	if _, err := ReadFrame(c); err == nil {
		t.Fatal("oversized frame was not rejected")
	}
	// A client can lose a connection in the middle of the next frame.
	interrupted, err := net.Dial("tcp", n.TCP.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := interrupted.Write([]byte{0, 0, 0, 16, '{'}); err != nil {
		t.Fatal(err)
	}
	interrupted.Close()

	reconnected, err := net.Dial("tcp", n.TCP.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer reconnected.Close()
	reconnected.SetDeadline(time.Now().Add(2 * time.Second))
	if err := WriteFrame(reconnected, Envelope{"secret", tx}); err != nil {
		t.Fatal(err)
	}
	raw, err := ReadFrame(reconnected)
	var repeat processing.Result
	if err != nil || models.Decode(bytes.NewReader(raw), &repeat) != nil || repeat.Status != "duplicate" {
		t.Fatalf("reconnected client got %s %v", raw, err)
	}

	u, err := net.Dial("udp", n.UDP.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	for _, v := range []string{"1", "4", "2"} {
		u.Write([]byte(strings.ReplaceAll(`{"stream":"test","sequence":SEQ}`, "SEQ", v)))
	}
	until := time.Now().Add(time.Second)
	for {
		s := n.Stats()
		if s.Packets == 3 && s.Reordered == 1 && s.Errors >= 3 {
			if s.Lost != 1 || s.Loss != 25 || s.Expected != 4 || s.Messages != 4 || s.Accepted != 1 || s.Duplicates != 2 || s.Rejected != 1 || s.Retries != 0 || !s.Listening || s.Port != n.TCP.Addr().(*net.TCPAddr).Port || s.Errors != 3 {
				t.Fatalf("%+v", s)
			}
			break
		}
		if time.Now().After(until) {
			t.Fatalf("%+v", s)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestRecentTCPEventsStayBounded(t *testing.T) {
	var n Network
	for i := range recentTCPEvents + 2 {
		kind := "connected"
		if i >= 2 {
			kind = "accepted"
		}
		n.observeTCP(kind, "tx")
	}
	stats := n.snapshotTCP()
	if len(stats.Events) != recentTCPEvents || stats.Accepted != recentTCPEvents || stats.Messages != stats.Accepted {
		t.Fatalf("%+v", stats)
	}
	for _, event := range stats.Events {
		if event.Kind != "accepted" {
			t.Fatal(event)
		}
	}
	n.observeTCP("read_error", "invalid id")
	events := n.snapshotTCP().Events
	if events[0].Kind != "read_error" || events[0].TransactionID != "" || stats.Events[0].Kind != "accepted" {
		t.Fatal("latest event missing, contains unsafe text or changed the earlier snapshot")
	}
}
