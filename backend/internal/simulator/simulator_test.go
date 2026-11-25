package simulator

import (
	"context"
	"strings"
	"testing"
	"time"

	"fraudgraph/internal/networking"
	"fraudgraph/internal/processing"
)

func TestGenerationAndControls(t *testing.T) {
	c := Config{Accounts: 20, Rate: 100, Seed: 12, Scenario: "mixed", StartAt: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}
	g := Generator{Config: c, Prefix: "test"}
	labels := map[string]bool{}
	for i := range 400 {
		tx, label := g.Next(i)
		again, truth := g.Next(i)
		if tx != again || label != truth || tx.Validate() != nil {
			t.Fatalf("%+v", tx)
		}
		labels[label] = true
	}
	if len(labels) != 6 {
		t.Fatal(labels)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p, _ := processing.New(ctx, 2, 16, 500, nil)
	n, err := networking.Start(ctx, "127.0.0.1:0", "127.0.0.1:0", "", p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); n.Wait() }()
	s := New(ctx, n.TCP.Addr().String(), "")
	defer s.Stop()
	wait := func(target int) {
		t.Helper()
		until := time.Now().Add(time.Second)
		for s.State().Sent < target {
			if time.Now().After(until) {
				t.Fatal(s.State())
			}
			time.Sleep(time.Millisecond)
		}
	}
	if err = s.Start(c); err != nil {
		t.Fatal(err)
	}
	wait(2)
	if err = s.Pause(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	count := s.State().Sent
	time.Sleep(30 * time.Millisecond)
	if s.State().Sent != count {
		t.Fatal("paused simulator continued")
	}
	if err = s.Resume(); err != nil {
		t.Fatal(err)
	}
	wait(count + 2)
	if err = s.Reset(ctx, p); err != nil {
		t.Fatal(err)
	}
	rows, _ := p.Snapshot()
	if len(rows) != 0 || s.State().Sent != 0 {
		t.Fatal("reset left state")
	}
}

func TestImport(t *testing.T) {
	csv := strings.Join(csvHeader, ",") + "\nt,a,b,100,USD,2025-01-01T00:00:00Z,payment,US,US,d,settled\n"
	rows, err := ReadImport(strings.NewReader(csv), "csv")
	if err != nil || len(rows) != 1 || rows[0].Amount != 100 {
		t.Fatal(rows, err)
	}
	if _, err = ReadImport(strings.NewReader(`[{"scenario":"cycle"}]`), "json"); err == nil {
		t.Fatal("accepted truth label")
	}
}
