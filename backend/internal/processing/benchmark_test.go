package processing

import (
	"context"
	"strconv"
	"testing"
	"time"

	"fraudgraph/internal/models"
)

func BenchmarkProcessTransaction(b *testing.B) {
	ctx, cancel := context.WithCancel(context.Background())
	p, _ := New(ctx, 4, 128, b.N, nil)
	defer func() { cancel(); p.Wait() }()
	tx := models.Transaction{Sender: "a", Receiver: "b", Amount: 42, Currency: "USD", Timestamp: time.Now().UTC(), Type: "payment", SourceCountry: "US", DestinationCountry: "US", DeviceID: "d", Status: "settled"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		tx.ID = strconv.Itoa(i)
		result, err := p.Submit(ctx, tx)
		if err != nil || result.Status != "accepted" {
			b.Fatal(result, err)
		}
	}
	b.StopTimer()
	b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "tx/s")
}
