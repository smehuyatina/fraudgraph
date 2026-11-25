package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"log"
	"os"
	"path/filepath"
	"time"

	"fraudgraph/internal/models"
	"fraudgraph/internal/simulator"
)

func main() {
	out := flag.String("out", "../datasets", "destination directory")
	count := flag.Int("count", 800, "number of transactions (1–1000)")
	flag.Parse()
	if *count < 1 || *count > 1000 {
		log.Fatal("count must be 1–1000")
	}
	g := simulator.Generator{Config: simulator.Config{Accounts: 128, Rate: 20, Seed: 42, Scenario: "mixed", StartAt: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}, Prefix: "demo"}
	rows := make([]models.Transaction, 0, *count)
	if err := os.MkdirAll(*out, 0755); err != nil {
		log.Fatal(err)
	}
	labels, err := os.Create(filepath.Join(*out, "demo-labels.csv"))
	if err != nil {
		log.Fatal(err)
	}
	w := csv.NewWriter(labels)
	w.Write([]string{"transaction_id", "scenario"})
	for index := range *count {
		tx, truth := g.Next(index)
		rows = append(rows, tx)
		w.Write([]string{tx.ID, truth})
	}
	w.Flush()
	if err = w.Error(); err != nil {
		log.Fatal(err)
	}
	if err = labels.Close(); err != nil {
		log.Fatal(err)
	}
	data, err := json.Marshal(rows)
	if err != nil {
		log.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(*out, "demo-transactions.json"), append(data, '\n'), 0644); err != nil {
		log.Fatal(err)
	}
}
