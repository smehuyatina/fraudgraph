package networking_test

import (
	"context"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"fraudgraph/internal/models"
	"fraudgraph/internal/networking"
	"fraudgraph/internal/processing"
	"fraudgraph/internal/simulator"
)

func BenchmarkConcurrentTCP(b *testing.B) {
	ctx, cancel := context.WithCancel(context.Background())
	p, _ := processing.New(ctx, 4, 128, b.N, nil)
	n, err := networking.Start(ctx, "127.0.0.1:0", "127.0.0.1:0", "", p)
	if err != nil {
		cancel()
		p.Wait()
		b.Fatal(err)
	}
	defer func() { cancel(); n.Wait(); p.Wait() }()
	now := time.Now().UTC()
	var ids atomic.Uint64
	var errors atomic.Uint64
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		client := simulator.Client{Address: n.ClientAddress()}
		defer client.Close()
		tx := models.Transaction{Sender: "a", Receiver: "b", Amount: 42, Currency: "USD", Timestamp: now, Type: "payment", SourceCountry: "US", DestinationCountry: "US", DeviceID: "d", Status: "settled"}
		for pb.Next() {
			tx.ID = strconv.FormatUint(ids.Add(1), 10)
			r, e := client.Send(ctx, tx)
			if e != nil || r.Status != "accepted" {
				errors.Add(1)
			}
		}
	})
	b.StopTimer()
	if errors.Load() != 0 {
		b.Fatal("failed acknowledgements", errors.Load())
	}
	b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "tx/s")
}
