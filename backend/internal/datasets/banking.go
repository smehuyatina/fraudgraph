package datasets

import (
	"cmp"
	"context"
	"errors"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"fraudgraph/internal/detection"
	"fraudgraph/internal/graph"
	"fraudgraph/internal/models"
	"fraudgraph/internal/risk"
)

const maxBankingRecords = 50_000

var bankingFields = []string{"id", "sender", "receiver", "amount_minor", "currency", "timestamp", "type",
	"source_country", "destination_country", "device_id", "status"}

type BankingOptions struct {
	File    string            `json:"file"`
	Columns map[string]string `json:"columns"`
}
type BankingSummary struct {
	Accounts       int                 `json:"accounts"`
	Transactions   int                 `json:"transactions"`
	Duplicates     int                 `json:"deduplicated_transactions"`
	Findings       []detection.Finding `json:"findings"`
	RiskBands      map[string]int      `json:"risk_bands"`
	AccountsByRisk []BankingRisk       `json:"accounts_by_risk"`
}
type BankingRisk struct {
	Account string     `json:"account"`
	Score   risk.Score `json:"score"`
}

func validBankingOptions(opts BankingOptions) bool {
	if !strings.EqualFold(path.Ext(opts.File), ".csv") || path.Base(opts.File) != opts.File || len(opts.File) > 180 ||
		len(opts.Columns) != len(bankingFields) {
		return false
	}
	seen := map[string]bool{}
	for _, field := range bankingFields {
		name := strings.ToLower(strings.TrimSpace(opts.Columns[field]))
		if name == "" || len(name) > 180 || seen[name] {
			return false
		}
		seen[name] = true
	}
	return true
}

func (e *Scanner) banking(ctx context.Context, job Scan) ([]ScanFile, *BankingSummary, error) {
	item, err := e.store.Get(job.DatasetID)
	if err != nil {
		return nil, nil, err
	}
	settings := job.BankingOptions
	result := &BankingSummary{Findings: []detection.Finding{}, AccountsByRisk: []BankingRisk{},
		RiskBands: map[string]int{"LOW": 0, "MEDIUM": 0, "HIGH": 0, "CRITICAL": 0}}
	rows := make([]models.Transaction, 0)
	ids := make(map[string]int)
	indexes := make([]int, len(bankingFields))
	var count int64
	err = e.store.readNamedCSV(item, strings.ToLower(settings.File), func(src io.Reader) error {
		n, err := walkCSV(contextReader{ctx, src}, maxBankingRecords, true, func(index int64, row []string) error {
			if index == -1 {
				names := make(map[string]bool)
				for _, name := range row {
					key := strings.ToLower(strings.TrimSpace(name))
					if names[key] {
						return errors.New("CSV header contains a duplicate column name.")
					}
					names[key] = true
				}
				for i, key := range bankingFields {
					indexes[i] = column(row, settings.Columns[key])
					if indexes[i] < 0 {
						return errors.New("A mapped banking column is absent: " + key)
					}
				}
				return nil
			}
			field := func(i int) string { return strings.TrimSpace(row[indexes[i]]) }
			amount, a := strconv.ParseInt(field(3), 10, 64)
			stamp, b := time.Parse(time.RFC3339, field(5))
			tx := models.Transaction{ID: field(0), Sender: field(1), Receiver: field(2), Amount: amount, Currency: field(4),
				Timestamp: stamp.UTC(), Type: field(6), SourceCountry: field(7), DestinationCountry: field(8),
				DeviceID: field(9), Status: field(10)}
			if a != nil || b != nil || tx.Validate() != nil {
				return errors.New("Invalid banking transaction at record " + strconv.FormatInt(index+1, 10))
			}
			if first, ok := ids[tx.ID]; ok {
				if rows[first] != tx {
					return errors.New("Conflicting transaction ID at record " + strconv.FormatInt(index+1, 10))
				}
				result.Duplicates++
				return nil
			}
			ids[tx.ID] = len(rows)
			rows = append(rows, tx)
			return nil
		}, func(n int64) { e.progress(job.ID, n) })
		count = n
		e.progress(job.ID, n)
		return err
	})
	files := []ScanFile{{Name: settings.File, Records: count}}
	if err != nil {
		return files, nil, err
	}
	if len(rows) == 0 {
		return files, nil, errors.New("The banking dataset contains no transactions.")
	}
	if err := ctx.Err(); err != nil {
		return files, nil, err
	}
	e.stage(job.ID, "graph_and_risk")
	network := graph.Build(rows)
	findings := detection.Analyze(network, e.detect)
	for i := range findings {
		if weight, ok := e.risk.Weights[findings[i].Type]; ok {
			findings[i].Contribution = weight
		}
	}
	slices.SortFunc(findings, func(a, b detection.Finding) int {
		if at := b.DetectedAt.Compare(a.DetectedAt); at != 0 {
			return at
		}
		return cmp.Compare(a.ID, b.ID)
	})
	scores := risk.Calculate(network, findings, risk.Prior(network, e.detect), e.risk)
	for id, score := range scores {
		result.RiskBands[score.Level]++
		if score.Points > 0 {
			result.AccountsByRisk = append(result.AccountsByRisk, BankingRisk{id, score})
		}
	}
	slices.SortFunc(result.AccountsByRisk, func(a, b BankingRisk) int {
		if rank := cmp.Compare(b.Score.Points, a.Score.Points); rank != 0 {
			return rank
		}
		return cmp.Compare(a.Account, b.Account)
	})
	result.AccountsByRisk = result.AccountsByRisk[:min(len(result.AccountsByRisk), 200)]
	if findings != nil {
		result.Findings = findings
	}
	result.Accounts, result.Transactions = len(network.Nodes), len(rows)
	return files, result, ctx.Err()
}
