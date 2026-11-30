package api

import (
	"context"
	"encoding/csv"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"fraudgraph/internal/datasets"
)

func (s *Server) mountScans(routes *http.ServeMux) {
	route := func(pattern string, handler http.HandlerFunc) {
		routes.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if s.scanner == nil {
				fail(w, http.StatusServiceUnavailable, "scan storage is disabled")
				return
			}
			handler(w, r)
		})
	}
	route("POST /api/v1/scans", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			ModelID   string                   `json:"model_id"`
			Banking   *datasets.BankingOptions `json:"banking"`
			DatasetID string                   `json:"dataset_id"`
			Research  datasets.ResearchOptions `json:"research"`
			Profile   string                   `json:"profile"`
		}
		if !read(w, r, 4096, &input) {
			return
		}
		if input.DatasetID == "" {
			fail(w, http.StatusBadRequest, "choose a dataset and supported scan profile")
			return
		}
		job, err := s.scanner.Queue(input.DatasetID, input.Profile, input.Research, input.Banking, input.ModelID)
		if !datasetError(w, err) {
			write(w, http.StatusAccepted, job)
		}
	})
	route("GET /api/v1/models", func(w http.ResponseWriter, r *http.Request) { page(w, r, s.scanner.Models()) })
	route("GET /api/v1/scans", func(w http.ResponseWriter, r *http.Request) {
		jobs := s.scanner.List()
		sort.Slice(jobs, func(i, j int) bool { return jobs[i].Created.After(jobs[j].Created) })
		page(w, r, jobs)
	})
	route("GET /api/v1/scans/{id}/stream", s.scanStream)
	route("GET /api/v1/scans/{id}", func(w http.ResponseWriter, r *http.Request) {
		job, err := s.scanner.Get(r.PathValue("id"))
		if !datasetError(w, err) {
			write(w, http.StatusOK, job)
		}
	})
	route("POST /api/v1/scans/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		job, err := s.scanner.Cancel(r.PathValue("id"))
		if !datasetError(w, err) {
			write(w, http.StatusOK, job)
		}
	})
	route("GET /api/v1/scans/{id}/findings", func(w http.ResponseWriter, r *http.Request) {
		job, err := s.scanner.Get(r.PathValue("id"))
		if datasetError(w, err) {
			return
		}
		if job.Status != "completed" || job.Banking == nil {
			datasetError(w, datasets.ErrConflict)
			return
		}
		if r.URL.Query().Get("format") != "csv" {
			page(w, r, job.Banking.Findings)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=fraudgraph-"+job.ID+"-findings.csv")
		out := csv.NewWriter(w)
		_ = out.Write([]string{"scan_id", "dataset", "finding_id", "method", "risk_points", "accounts", "transactions", "explanation"})
		for _, finding := range job.Banking.Findings {
			_ = out.Write([]string{job.ID, csvCell(job.DatasetName), finding.ID, csvCell(finding.Type),
				strconv.Itoa(finding.Contribution), csvCell(strings.Join(finding.Accounts, " ")),
				csvCell(strings.Join(finding.Transactions, " ")), csvCell(finding.Explanation)})
		}
		out.Flush()
	})
	route("GET /api/v1/scans/{id}/report", func(w http.ResponseWriter, r *http.Request) {
		job, err := s.scanner.Get(r.PathValue("id"))
		if datasetError(w, err) {
			return
		}
		if job.Status != "completed" {
			datasetError(w, datasets.ErrConflict)
			return
		}
		report := map[string]any{"scan_id": job.ID, "dataset": job.DatasetName, "sha256": job.DatasetSHA256,
			"profile": job.Profile, "completed_at": job.Finished, "csv_files": job.Files, "records": job.Records}
		switch job.Profile {
		case "banking":
			report["method"] = "FraudGraph account-level deterministic rules and heuristic risk"
			report["risk_indicators"] = job.Banking
		case "elliptic1", "elliptic1_train", "elliptic1_infer":
			report["method"] = "Graph reconstruction, weak components and degree"
			report["source"] = "https://www.kaggle.com/datasets/ellipticco/elliptic-data-set"
			report["graph"] = map[string]any{"nodes": job.Graph.Nodes, "edges": job.Graph.Edges,
				"weak_components": job.Graph.Components, "source_label_counts": job.Graph.Labels, "time_step_counts": job.Graph.TimeSteps}
		case "elliptic2_research", "elliptic2_train", "elliptic2_infer":
			report["method"] = "Seeded or explicit component selection and induced cluster subgraphs"
			report["source"] = "https://www.kaggle.com/datasets/ellipticco/elliptic2-data-set"
			report["seed"] = job.Research.Options.Seed
			report["edge_source"] = job.Research.EdgeSource
			groups := make([]map[string]any, 0, len(job.Research.Components))
			for _, group := range job.Research.Components {
				groups = append(groups, map[string]any{"source_label": group.SourceLabel, "nodes": len(group.Nodes), "edges": len(group.Edges), "truncated": group.Truncated})
			}
			report["subgraphs"] = groups
			report["scope"] = "Supplied membership and edge files only."
		default:
			report["method"] = "Bounded CSV structure validation and record counts"
		}
		report["limitations"] = []string{"Risk indicators are investigative leads.", "This scan did not request external intelligence."}
		if job.Model != nil {
			model := job.Model
			report["model"] = map[string]any{"id": model.ID, "version": model.Version, "training_sha256": model.TrainingSHA,
				"features": model.Features, "threshold": model.Threshold, "training_labels": model.TrainingLabels,
				"calibration_labels": model.CalibrationLabels, "holdout": model.Metrics, "limitations": model.Limits, "quality": model.Quality}
		}
		if job.Inference != nil {
			report["inference"] = map[string]any{"model_id": job.Inference.ModelID, "version": job.Inference.Version,
				"threshold": job.Inference.Threshold, "transactions": job.Inference.Transactions, "components": job.Inference.Components, "indicators": job.Inference.Indicators}
		}
		write(w, http.StatusOK, report)
	})
	route("GET /api/v1/scans/{id}/results", func(w http.ResponseWriter, r *http.Request) {
		job, err := s.scanner.Get(r.PathValue("id"))
		if datasetError(w, err) {
			return
		}
		if job.Status != "completed" {
			datasetError(w, datasets.ErrConflict)
			return
		}
		if r.URL.Query().Get("download") == "1" {
			w.Header().Set("Content-Disposition", "attachment; filename=fraudgraph-"+job.ID+".json")
		}
		write(w, http.StatusOK, job)
	})
}

func csvCell(value string) string {
	trimmed := strings.TrimLeftFunc(value, unicode.IsSpace)
	if value != "" && (strings.ContainsRune("\t\r\n", rune(value[0])) ||
		trimmed != "" && strings.ContainsRune("=+-@＝＋－＠", []rune(trimmed)[0])) {
		return "'" + value
	}
	return value
}

func (s *Server) scanStream(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	status, err := s.scanner.Get(id)
	if datasetError(w, err) {
		return
	}
	select {
	case s.streams <- struct{}{}:
		defer func() { <-s.streams }()
	default:
		fail(w, http.StatusTooManyRequests, "stream limit reached")
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"fg.v1"}})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	ctx := conn.CloseRead(r.Context())
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		run, cancel := context.WithTimeout(ctx, 2*time.Second)
		err = wsjson.Write(run, conn, status)
		cancel()
		if err != nil {
			return
		}
		if status.Status != "running" && status.Status != "queued" {
			conn.Close(websocket.StatusNormalClosure, "scan complete")
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-s.ctx.Done():
			return
		case <-ticker.C:
		}
		status, err = s.scanner.Get(id)
		if err != nil {
			return
		}
	}
}
