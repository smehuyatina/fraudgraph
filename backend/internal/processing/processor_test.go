package processing

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"fraudgraph/internal/models"
)

func TestConcurrentIdempotency(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p, _ := New(ctx, 4, 64, 1, nil)
	tx := models.Transaction{ID: "tx", Sender: "a", Receiver: "b", Amount: 42, Currency: "USD", Timestamp: time.Now(), Type: "transfer", SourceCountry: "US", DestinationCountry: "US", DeviceID: "d", Status: "settled"}
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			r, e := p.Submit(ctx, tx)
			if e != nil {
				t.Error(e)
			}
			if r.Status == "accepted" {
				accepted.Add(1)
			}
		})
	}
	wg.Wait()
	if accepted.Load() != 1 {
		t.Fatal(accepted.Load())
	}
	tx.Amount++
	if _, e := p.Submit(ctx, tx); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	tx.ID = "different"
	if _, e := p.Submit(ctx, tx); !errors.Is(e, ErrCapacity) {
		t.Fatal(e)
	}
	tx.Amount = -1
	if _, e := p.Submit(ctx, tx); e == nil {
		t.Fatal("accepted invalid amount")
	}
}

type blockedStore struct {
	entered chan struct{}
	release chan struct{}
}

func (s *blockedStore) Load(context.Context, int) ([]models.Transaction, error) { return nil, nil }
func (s *blockedStore) Reset(context.Context) error                             { return nil }
func (s *blockedStore) Insert(ctx context.Context, _ models.Transaction) error {
	select {
	case s.entered <- struct{}{}:
	default:
	}
	select {
	case <-s.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestBackpressureAndResetBarrier(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	s := &blockedStore{entered: make(chan struct{}, 1), release: make(chan struct{})}
	p, _ := New(ctx, 1, 1, 8, s)
	defer func() { cancel(); p.Wait() }()
	tx := models.Transaction{ID: "a-1", Sender: "a", Receiver: "b", Amount: 42, Currency: "USD", Timestamp: time.Now().UTC(), Type: "transfer", SourceCountry: "US", DestinationCountry: "US", DeviceID: "d", Status: "settled"}
	submit := func(id string) {
		row := tx
		row.ID = id
		p.Submit(ctx, row)
	}
	go submit("a-1")
	select {
	case <-s.entered:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	go submit("a-2")
	for p.Activity().Queued < 1 && ctx.Err() == nil {
		time.Sleep(time.Millisecond)
	}
	third := tx
	third.ID = "a-3"
	if _, err := p.Submit(ctx, third); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	close(s.release)
	old := p.generation.Load()
	if err := p.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := p.commit(third, old); !errors.Is(err, ErrReset) {
		t.Fatal("stale generation", err)
	}
	rows, _ := p.Snapshot()
	if len(rows) != 0 {
		t.Fatal("reset left transactions", len(rows))
	}
}
