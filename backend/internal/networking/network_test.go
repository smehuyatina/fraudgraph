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
		if s.Packets == 3 && s.Reordered == 1 {
			if s.Lost != 1 || s.Loss != 25 || s.Expected != 4 || s.Messages != 3 || s.Errors != 2 {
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
