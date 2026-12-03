package datasets

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"fraudgraph/internal/detection"
	"fraudgraph/internal/risk"
)

const maxHistory = 128
const maxScanRecords = 5_000_000
const scanTimeout = 10 * time.Minute

type Scan struct {
	ModelID          string           `json:"model_id,omitempty"`
	Model            *ModelArtifact   `json:"model,omitempty"`
	Inference        *Inference       `json:"inference,omitempty"`
	BankingOptions   *BankingOptions  `json:"banking_options,omitempty"`
	Banking          *BankingSummary  `json:"banking,omitempty"`
	ResearchOptions  ResearchOptions  `json:"research_options,omitempty"`
	Research         *ResearchSummary `json:"research,omitempty"`
	Profile          string           `json:"profile"`
	Graph            *EllipticSummary `json:"graph,omitempty"`
	ID               string           `json:"id"`
	DatasetID        string           `json:"dataset_id"`
	DatasetName      string           `json:"dataset_name"`
	DatasetSHA256    string           `json:"dataset_sha256"`
	Status           string           `json:"status"`
	Stage            string           `json:"stage"`
	Created          time.Time        `json:"created"`
	Started          *time.Time       `json:"started,omitempty"`
	Finished         *time.Time       `json:"finished,omitempty"`
	Files            []ScanFile       `json:"files,omitempty"`
	Records          int64            `json:"records"`
	RecordsPerSecond float64          `json:"records_per_second"`
	Error            string           `json:"error,omitempty"`
}
type ScanFile struct {
	Name    string `json:"name"`
	Records int64  `json:"records"`
}

type Scanner struct {
	stop    context.CancelFunc
	workers sync.WaitGroup
	detect  detection.Config
	risk    risk.Config
	store   *Store
	root    string
	mu      sync.Mutex
	jobs    map[string]Scan
	cancel  map[string]context.CancelFunc
	wake    chan struct{}
}

func (s *Store) StartScans(ctx context.Context, workers int, dc detection.Config, rc risk.Config) (*Scanner, error) {
	if workers < 1 || workers > 4 {
		return nil, ErrInvalid
	}
	root := filepath.Join(s.root, "_scans")
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	e := &Scanner{detect: dc, risk: rc, store: s, root: root, jobs: make(map[string]Scan), cancel: make(map[string]context.CancelFunc), wake: make(chan struct{}, workers)}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok || !idPattern.MatchString(id) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, entry.Name()))
		if err != nil {
			return nil, err
		}
		var job Scan
		if err := json.Unmarshal(raw, &job); err != nil {
			return nil, err
		}
		if job.Status == "running" {
			job.Status, job.Stage, job.Error = "failed", "interrupted", "The service stopped before this scan completed."
			now := time.Now().UTC()
			job.Finished = &now
			if err := e.save(job); err != nil {
				return nil, err
			}
		}
		e.jobs[id] = job
	}
	run, stop := context.WithCancel(ctx)
	e.stop = stop
	s.scans = e
	for range workers {
		e.workers.Go(func() { e.work(run) })
	}
	return e, nil
}

func (e *Scanner) Queue(id, profile string, research ResearchOptions, banking *BankingOptions, modelID string) (Scan, error) {
	switch profile {
	case "elliptic2_research", "elliptic2_infer":
		if research.Sample < 1 || research.Sample > maxResearchGroups || len(research.Component) > 20 {
			return Scan{}, ErrInvalid
		}
	case "elliptic2_train":
		if research.Sample < 64 || research.Sample > maxResearchTrainSample || research.Component != "" {
			return Scan{}, ErrInvalid
		}
	case "quick", "banking", "elliptic1", "elliptic1_train", "elliptic1_infer":
		if research != (ResearchOptions{}) {
			return Scan{}, ErrInvalid
		}
	default:
		return Scan{}, ErrInvalid
	}
	if profile == "banking" {
		if banking == nil || !validBankingOptions(*banking) {
			return Scan{}, ErrInvalid
		}
	} else if banking != nil {
		return Scan{}, ErrInvalid
	}
	e.store.mu.Lock()
	defer e.store.mu.Unlock()
	item, err := e.store.load(id)
	if err != nil {
		return Scan{}, err
	}
	if item.SHA256 == "" {
		return Scan{}, ErrConflict
	}
	hasCSV := false
	for _, f := range item.Files {
		switch strings.ToLower(path.Ext(f.Name)) {
		case ".csv", ".zip":
			hasCSV = true
		}
	}
	if !hasCSV {
		return Scan{}, ErrInvalid
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.jobs) >= maxHistory {
		return Scan{}, ErrCapacity
	}
	if e.active(id) {
		return Scan{}, ErrConflict
	}
	if profile == "elliptic1_infer" || profile == "elliptic2_infer" {
		model := e.jobs[modelID]
		if model.Status != "completed" || model.Model == nil {
			return Scan{}, ErrInvalid
		}
		if profile == "elliptic2_infer" {
			if model.Model.DatasetType != "elliptic2" {
				return Scan{}, ErrInvalid
			}
			if err := model.Model.requireResearchQuality(); err != nil {
				return Scan{}, err
			}
		} else if model.Model.Version != ellipticVersion {
			return Scan{}, ErrInvalid
		}
	} else if modelID != "" {
		return Scan{}, ErrInvalid
	}
	jobID, err := newID()
	if err != nil {
		return Scan{}, err
	}
	job := Scan{ModelID: modelID, Profile: profile, BankingOptions: banking, ResearchOptions: research, ID: jobID, DatasetID: id, DatasetName: item.Name, DatasetSHA256: item.SHA256, Status: "queued", Stage: "queued", Created: time.Now().UTC()}
	if err := e.save(job); err != nil {
		return Scan{}, err
	}
	e.jobs[job.ID] = job
	e.notify()
	return job, nil
}

func (e *Scanner) List() []Scan {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]Scan, 0, len(e.jobs))
	for _, job := range e.jobs {
		job.Files, job.Graph, job.Research, job.Banking = nil, nil, nil, nil
		job.BankingOptions, job.Model, job.Inference = nil, nil, nil
		out = append(out, job)
	}
	return out
}
func (e *Scanner) Get(id string) (Scan, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	job, ok := e.jobs[id]
	if !ok {
		return job, ErrNotFound
	}
	if job.Model != nil {
		view := job.Model.withQuality()
		job.Model = &view
	}
	return job, nil
}
func (e *Scanner) Cancel(id string) (Scan, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	job, ok := e.jobs[id]
	if !ok {
		return job, ErrNotFound
	}
	if job.Status == "cancelled" {
		return job, nil
	}
	if job.Status != "running" && job.Status != "queued" {
		return job, ErrConflict
	}
	now := time.Now().UTC()
	job.Status, job.Stage, job.Finished = "cancelled", "cancelled", &now
	if err := e.save(job); err != nil {
		return job, err
	}
	e.jobs[id] = job
	if cancel := e.cancel[id]; cancel != nil {
		cancel()
	}
	return job, nil
}

func (e *Scanner) active(datasetID string) bool {
	for _, job := range e.jobs {
		if job.DatasetID == datasetID && (job.Status == "running" || job.Status == "queued" || e.cancel[job.ID] != nil) {
			return true
		}
	}
	return false
}

func (e *Scanner) notify() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

func (e *Scanner) work(ctx context.Context) {
	for ctx.Err() == nil {
		run, job, ok := e.claim(ctx)
		if !ok {
			select {
			case <-ctx.Done():
				return
			case <-e.wake:
				continue
			case <-time.After(time.Second):
				continue
			}
		}
		var err error
		var result scanOutput
		switch job.Profile {
		case "elliptic1", "elliptic1_train", "elliptic1_infer":
			var network *ellipticNetwork
			result.files, result.graph, network, err = e.elliptic1(run, job)
			if err == nil {
				switch job.Profile {
				case "elliptic1_train":
					e.stage(job.ID, "training_model")
					result.model, err = trainElliptic(run, job, network)
				case "elliptic1_infer":
					e.stage(job.ID, "model_inference")
					var model Scan
					model, err = e.Get(job.ModelID)
					if err == nil && model.Model != nil {
						result.inference, err = scoreElliptic(run, model.Model, result.graph, network)
					} else {
						err = ErrInvalid
					}
				}
			}
		case "elliptic2_research", "elliptic2_train", "elliptic2_infer":
			result.files, result.research, err = e.research(run, job)
			if err == nil {
				switch job.Profile {
				case "elliptic2_train":
					e.stage(job.ID, "training_model")
					result.model, err = trainResearch(run, job, result.research)
					result.research.Components = result.research.Components[:min(len(result.research.Components), maxResearchGroups)]
				case "elliptic2_infer":
					e.stage(job.ID, "model_inference")
					var model Scan
					model, err = e.Get(job.ModelID)
					if err == nil && model.Model != nil {
						result.inference, err = scoreResearch(run, model.Model, result.research)
					} else {
						err = ErrInvalid
					}
				}
			}
		case "banking":
			result.files, result.banking, err = e.banking(run, job)
		default:
			result.files, err = e.scan(run, job)
		}
		e.finish(job.ID, result, err)
	}
}

func (e *Scanner) claim(ctx context.Context) (context.Context, Scan, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var chosen Scan
	for _, job := range e.jobs {
		if job.Status == "queued" && (chosen.ID == "" || job.Created.Before(chosen.Created)) {
			chosen = job
		}
	}
	if chosen.ID == "" {
		return ctx, chosen, false
	}
	now := time.Now().UTC()
	chosen.Status, chosen.Stage, chosen.Started = "running", "reading_csv", &now
	if err := e.save(chosen); err != nil {
		return ctx, chosen, false
	}
	run, cancel := context.WithTimeout(ctx, scanTimeout)
	e.cancel[chosen.ID] = cancel
	e.jobs[chosen.ID] = chosen
	e.notify()
	return run, chosen, true
}

func (e *Scanner) progress(id string, records int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	job := e.jobs[id]
	if job.Status == "running" && job.Started != nil {
		job.Records = records
		job.RecordsPerSecond = float64(records) / max(time.Since(*job.Started).Seconds(), 0.001)
		e.jobs[id] = job
	}
}

type scanOutput struct {
	model     *ModelArtifact
	inference *Inference
	files     []ScanFile
	graph     *EllipticSummary
	research  *ResearchSummary
	banking   *BankingSummary
}

func (e *Scanner) stage(id, stage string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	job := e.jobs[id]
	if job.Status == "running" {
		job.Stage = stage
		e.jobs[id] = job
	}
}

func (e *Scanner) finish(id string, result scanOutput, scanErr error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.cancel[id]()
	delete(e.cancel, id)
	job := e.jobs[id]
	if job.Status != "running" {
		return
	}
	now := time.Now().UTC()
	job.Finished = &now
	job.Status, job.Stage = "completed", "complete"
	if scanErr != nil {
		job.Status, job.Stage, job.Error = "failed", "failed", scanErr.Error()
	}
	job.Files, job.Graph, job.Research, job.Banking = result.files, result.graph, result.research, result.banking
	job.Model, job.Inference = result.model, result.inference
	if scanErr == nil {
		job.Records = 0
		for _, file := range result.files {
			job.Records += file.Records
		}
	}
	job.RecordsPerSecond = float64(job.Records) / max(now.Sub(*job.Started).Seconds(), 0.001)
	if err := e.save(job); err != nil {
		job.Status, job.Stage, job.Error = "failed", "failed", "Could not persist scan results."
	}
	e.jobs[id] = job
}

func (e *Scanner) scan(ctx context.Context, job Scan) ([]ScanFile, error) {
	item, err := e.store.Get(job.DatasetID)
	if err != nil {
		return nil, ErrNotFound
	}
	results := make([]ScanFile, 0)
	var count int64
	add := func(name string, src io.Reader) error {
		if !strings.EqualFold(path.Ext(name), ".csv") {
			return nil
		}
		rowCount, err := countCSV(contextReader{ctx, src}, maxScanRecords-count, func(n int64) {
			e.progress(job.ID, count+n)
		})
		if err != nil {
			e.progress(job.ID, count+rowCount)
			return err
		}
		count += rowCount
		results = append(results, ScanFile{Name: name, Records: rowCount})
		e.progress(job.ID, count)
		return nil
	}
	for i, file := range item.Files {
		filename := e.store.file(item.ID, i)
		if strings.EqualFold(path.Ext(file.Name), ".zip") {
			if err := visitZIP(filename, add); err != nil {
				return results, err
			}
			continue
		}
		if !strings.EqualFold(path.Ext(file.Name), ".csv") {
			continue
		}
		src, err := os.Open(filename)
		if err != nil {
			return results, errors.New("Stored file could not be opened.")
		}
		err = add(file.Name, src)
		src.Close()
		if err != nil {
			return results, err
		}
	}
	if len(results) == 0 {
		return nil, errors.New("The dataset contains no CSV files.")
	}
	return results, nil
}

// Limit the full record before handing it to encoding/csv, including quoted newlines.
func countCSV(src io.Reader, limit int64, progress func(int64)) (int64, error) {
	return walkCSV(src, limit, true, nil, progress)
}

func walkCSV(src io.Reader, limit int64, header bool, visit func(int64, []string) error, progress func(int64)) (int64, error) {
	reader := bufio.NewReaderSize(src, 128<<10)
	var count int64
	var width int
	var record []byte
	for {
		line, readErr := reader.ReadSlice('\n')
		if len(line) == 0 && errors.Is(readErr, io.EOF) && len(record) == 0 {
			if width == 0 {
				return count, errors.New("CSV is empty.")
			}
			return count, nil
		}
		if len(record)+len(line) > 128<<10 || errors.Is(readErr, bufio.ErrBufferFull) {
			return count, errors.New("CSV record exceeds 128 KiB.")
		}
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return count, errors.New("CSV read was interrupted or the archive failed validation.")
		}
		record = append(record, line...)
		parser := csv.NewReader(bytes.NewReader(record))
		row, err := parser.Read()
		if parse, ok := err.(*csv.ParseError); ok && errors.Is(parse.Err, csv.ErrQuote) && readErr == nil && len(record) > 0 {
			// A closing quote may arrive on the next physical line.
			continue
		}
		if errors.Is(err, io.EOF) && len(bytes.TrimSpace(record)) == 0 {
			record = record[:0]
			continue
		}
		if err != nil || len(row) > 256 || width != 0 && len(row) != width {
			return count, errors.New("Malformed CSV record or inconsistent column count.")
		}
		first := width == 0
		if first {
			width = len(row)
			row[0] = strings.TrimPrefix(row[0], "\ufeff")
		}
		if visit != nil {
			index := count
			if first && header {
				index = -1
			}
			if err := visit(index, row); err != nil {
				return count, err
			}
		}
		if !first || !header {
			if count >= limit {
				return count, errors.New("CSV scan exceeded its record limit.")
			}
			count++
			if count%1024 == 0 {
				progress(count)
			}
		}
		record = record[:0]
	}
}

func (e *Scanner) save(job Scan) error {
	return saveJSON(e.root, job.ID+".json", job)
}
