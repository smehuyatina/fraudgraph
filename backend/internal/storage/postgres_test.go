package storage

import (
	"context"
	"os"
	"testing"
	"time"

	"fraudgraph/internal/models"
	"fraudgraph/internal/processing"
)

func TestPostgresReplay(t *testing.T) {
	url := os.Getenv("FG_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set FG_TEST_DATABASE_URL to a disposable database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pg, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := Open(ctx, url); err == nil {
		other.Close(ctx)
		t.Fatal("second writer acquired lease")
	}
	if err = pg.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	tx := models.Transaction{ID: "test-replay", Sender: "a", Receiver: "b", Amount: 15, Currency: "USD", Timestamp: time.Now().UTC(), Type: "transfer", SourceCountry: "US", DestinationCountry: "US", DeviceID: "d", Status: "settled"}
	run, stop := context.WithCancel(ctx)
	p, err := processing.New(run, 2, 8, 8, pg)
	if err != nil {
		stop()
		t.Fatal(err)
	}
	result, err := p.Submit(ctx, tx)
	stop()
	p.Wait()
	if err != nil || result.Status != "accepted" {
		t.Fatal(result, err)
	}
	if err = pg.Close(ctx); err != nil {
		t.Fatal(err)
	}
	pg, err = Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close(ctx)
	run, stop = context.WithCancel(ctx)
	p, err = processing.New(run, 2, 8, 8, pg)
	if err != nil {
		stop()
		t.Fatal(err)
	}
	defer func() { stop(); p.Wait() }()
	rows, _ := p.Snapshot()
	if len(rows) != 1 || rows[0] != tx {
		t.Fatal(rows)
	}
	result, err = p.Submit(ctx, tx)
	if err != nil || result.Status != "duplicate" {
		t.Fatal(result, err)
	}
	if err = p.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	rows, err = pg.Load(ctx, 8)
	if err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
}
