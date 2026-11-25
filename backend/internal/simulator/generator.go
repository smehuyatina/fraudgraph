package simulator

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"slices"
	"strconv"
	"time"

	"fraudgraph/internal/models"
)

type Config struct {
	Accounts int       `json:"accounts"`
	Rate     int       `json:"rate"`
	Seed     int64     `json:"seed"`
	Scenario string    `json:"scenario"`
	StartAt  time.Time `json:"start_at,omitempty"`
}

var Scenarios = []string{"normal", "mixed", "cycle", "mule", "structuring", "velocity", "ring"}

func (c Config) Validate() error {
	if c.Accounts < 20 || c.Accounts > 10000 || c.Rate < 1 || c.Rate > 250 || !slices.Contains(Scenarios, c.Scenario) ||
		(!c.StartAt.IsZero() && (c.StartAt.Year() < 2000 || c.StartAt.After(time.Now().Add(-40*time.Minute)))) {
		return errors.New("require 20–10000 accounts, 1–250 TPS, a supported scenario and a start time at least 40 minutes in the past")
	}
	return nil
}

type Generator struct {
	Config
	Prefix string
}

func (g Generator) Next(index int) (models.Transaction, string) {
	r := rand.New(rand.NewSource(g.Seed + int64(index)*7919))
	firstMerchant := max(17, g.Accounts*3/4)
	consumer := 15 + r.Intn(firstMerchant-15)
	merchant := firstMerchant + r.Intn(g.Accounts-firstMerchant)
	sender, receiver := consumer, merchant
	amount := int64(300 + r.Intn(7000) + r.Intn(15000))
	kind := "payment"
	switch activity := r.Intn(100); {
	case activity < 7:
		kind = "transfer"
		receiver = 15 + ((consumer-15)+1+r.Intn(firstMerchant-16))%(firstMerchant-15)
	case activity < 10:
		kind, sender, receiver = "payout", merchant, 10+r.Intn(5)
		amount *= 3
	case activity < 12:
		kind, sender, receiver = "refund", merchant, consumer
		amount /= 2
	}
	countries := []string{"US", "GB", "DE", "SG", "KR"}
	src, dst := "US", "US"
	if r.Intn(8) == 0 {
		dst = countries[r.Intn(len(countries))]
	}
	status := "settled"
	if q := r.Intn(100); q < 2 {
		status = "failed"
	} else if q < 5 {
		status = "pending"
	}
	scenario := g.Scenario
	if scenario == "mixed" {
		scenario = []string{"cycle", "mule", "structuring", "velocity", "ring"}[(index/40)%5]
	}
	slot := index % 40
	label := "normal"
	switch {
	case scenario == "cycle" && slot < 3:
		sender, receiver, amount = slot, (slot+1)%3, 92000
		label = scenario
	case scenario == "mule" && slot < 12:
		intermediary := 3
		if g.Scenario == "mixed" {
			intermediary = 6
		}
		if slot < 6 {
			sender, receiver = 20+slot, intermediary
		} else {
			sender, receiver = intermediary, 32+slot
		}
		sender %= g.Accounts
		receiver %= g.Accounts
		if sender == receiver {
			receiver = (receiver + 1) % g.Accounts
		}
		amount = 40000
		label = scenario
	case scenario == "structuring" && slot < 8:
		sender, receiver, amount = 4, 30+slot, 18000+int64(r.Intn(1000))
		receiver %= g.Accounts
		label = scenario
	case scenario == "velocity" && slot < 16:
		sender, receiver, amount = 5, 15+slot, 60000+int64(r.Intn(60000))
		receiver %= g.Accounts
		if sender == receiver {
			receiver = (receiver + 1) % g.Accounts
		}
		label = scenario
	case scenario == "ring" && slot < 12:
		sender = 6 + slot/3
		receiver = 6 + (slot/3+1+slot%3)%4
		amount = 90000
		label = scenario
	}
	if label != "normal" {
		kind, status = "transfer", "settled"
	}
	return models.Transaction{ID: fmt.Sprintf("%s-%07d", g.Prefix, index+1), Sender: fmt.Sprintf("AC-%05d", sender+1), Receiver: fmt.Sprintf("AC-%05d", receiver+1), Amount: amount, Currency: "USD", Timestamp: g.StartAt.Add(time.Duration(index) * 40 * time.Millisecond), Type: kind, SourceCountry: src, DestinationCountry: dst, DeviceID: fmt.Sprintf("DEV-%05d", sender+1), Status: status}, label
}

var csvHeader = []string{"id", "sender", "receiver", "amount_minor", "currency", "timestamp", "type", "source_country", "destination_country", "device_id", "status"}

func ReadImport(r io.Reader, format string) ([]models.Transaction, error) {
	var rows []models.Transaction
	switch format {
	case "json":
		if err := models.Decode(r, &rows); err != nil {
			return nil, err
		}
	case "csv":
		reader := csv.NewReader(r)
		header, err := reader.Read()
		if err != nil || !slices.Equal(header, csvHeader) {
			return nil, errors.New("invalid CSV header")
		}
		for len(rows) <= 1000 {
			record, err := reader.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			amount, err := strconv.ParseInt(record[3], 10, 64)
			if err != nil {
				return nil, fmt.Errorf("row %d: invalid amount", len(rows)+2)
			}
			at, err := time.Parse(time.RFC3339Nano, record[5])
			if err != nil {
				return nil, fmt.Errorf("row %d: invalid timestamp", len(rows)+2)
			}
			rows = append(rows, models.Transaction{ID: record[0], Sender: record[1], Receiver: record[2], Amount: amount, Currency: record[4], Timestamp: at, Type: record[6], SourceCountry: record[7], DestinationCountry: record[8], DeviceID: record[9], Status: record[10]})
		}
	default:
		return nil, errors.New("supported import formats are csv and json")
	}
	if len(rows) == 0 || len(rows) > 1000 {
		return nil, errors.New("import must contain 1–1000 transactions")
	}
	for i, t := range rows {
		if err := t.Validate(); err != nil {
			return nil, fmt.Errorf("record %d: %w", i+1, err)
		}
	}
	return rows, nil
}
