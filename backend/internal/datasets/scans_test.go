package datasets

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"fraudgraph/internal/detection"
	"fraudgraph/internal/risk"
)

func storeCSV(t *testing.T, s *Store, name string, names, contents []string) Dataset {
	t.Helper()
	files := make([]File, len(names))
	for i, filename := range names {
		files[i] = File{Name: filename, Size: int64(len(contents[i]))}
	}
	d, err := s.Create(name, files)
	if err != nil {
		t.Fatal(err)
	}
	for i, contents := range contents {
		if _, err := s.Put(d.ID, i, 0, int64(len(contents)), strings.NewReader(contents)); err != nil {
			t.Fatal(err)
		}
	}
	d, err = s.Seal(t.Context(), d.ID)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestScanHistoryAndElliptic1(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	s, err := Open(root, "", 32<<20, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	features := "10,1" + strings.Repeat(",0", 165) + "\n" +
		"11,2" + strings.Repeat(",0", 165) + "\n" +
		"12,2" + strings.Repeat(",0", 165) + "\n"
	item := storeCSV(t, s, "synthetic Elliptic1",
		[]string{"elliptic_txs_features.csv", "elliptic_txs_classes.csv", "elliptic_txs_edgelist.csv"},
		[]string{features, "txId,class\n10,unknown\n11,2\n12,1\n", "txId1,txId2\n10,11\n11,12\n"})
	view, err := s.Preview(item.ID)
	if err != nil || view.Status != "sample_matched" {
		t.Fatalf("recognition: %+v %v", view, err)
	}

	// Persist a queued job with no live workers, then restart and claim it.
	stopped, stop := context.WithCancel(t.Context())
	stop()
	engine, err := s.StartScans(stopped, 1, detection.Defaults(), risk.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	q, err := engine.Queue(item.ID, "elliptic1", ResearchOptions{}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(item.ID); !errors.Is(err, ErrConflict) {
		t.Fatal("active data could be deleted", err)
	}
	cancelled, err := engine.Cancel(q.ID)
	if err != nil || cancelled.Status != "cancelled" {
		t.Fatalf("cancel: %+v %v", cancelled, err)
	}
	q, err = engine.Queue(item.ID, "elliptic1", ResearchOptions{}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	reopened, err := Open(root, "", 32<<20, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	ctx, stopWorkers := context.WithCancel(t.Context())
	defer stopWorkers()
	engine, err = reopened.StartScans(ctx, 1, detection.Defaults(), risk.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	result, err := engine.Get(q.ID)
	for err == nil && result.Status != "completed" && result.Status != "failed" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		result, err = engine.Get(q.ID)
	}
	if err != nil || result.Status != "completed" || result.Records != 8 || result.Graph == nil {
		t.Fatalf("scan %+v %v", result, err)
	}
	g := result.Graph
	if g.Nodes != 3 || g.Edges != 2 || g.Components != 1 || g.Labels["unknown"] != 1 || g.Root != "11" || len(g.NeighborhoodEdges) != 2 {
		t.Fatalf("graph %+v", g)
	}
	cancelled, err = engine.Get(cancelled.ID)
	if err != nil || cancelled.Status != "cancelled" {
		t.Fatalf("cancel history %+v %v", cancelled, err)
	}
}

func TestCountCSVBoundsAndQuotedRows(t *testing.T) {
	count, err := countCSV(strings.NewReader("key,value\nfirst,\"line\ncontinued\"\nsecond,plain\n"), 2, func(int64) {})
	if err != nil || count != 2 {
		t.Fatalf("%d %v", count, err)
	}
	for _, input := range []string{"key,value\n1,2,3\n", "key,value\n1,\"" + strings.Repeat("x", 128<<10) + "\n"} {
		if _, err := countCSV(strings.NewReader(input), 2, func(int64) {}); err == nil {
			t.Fatal("invalid row accepted")
		}
	}
}

func TestResearchUsesOnlySelectedNodeMemberships(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"), "", 32<<20, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	d := storeCSV(t, s, "synthetic Elliptic2",
		[]string{"connected_components.csv", "nodes.csv", "background_edges.csv"},
		[]string{"ccId,ccLabel\n10,licit\n11,illicit\n12,unknown\n",
			"clId,ccId\n1,10\n2,10\n2,11\n3,11\n4,12\n",
			"clId1,clId2\n1,2\n2,3\n2,1\n3,4\n1,2\n"})
	preview, err := s.Preview(d.ID)
	if err != nil || preview.Status != "research_sample_matched" {
		t.Fatalf("%+v %v", preview, err)
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	e, err := s.StartScans(ctx, 1, detection.Defaults(), risk.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	run := func(options ResearchOptions) Scan {
		t.Helper()
		job, err := e.Queue(d.ID, "elliptic2_research", options, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			job, err = e.Get(job.ID)
			if err != nil {
				t.Fatal(err)
			}
			if job.Status == "completed" {
				return job
			}
			if job.Status == "failed" {
				t.Fatal(job.Error)
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("research did not complete")
		return Scan{}
	}
	selected := run(ResearchOptions{Sample: 1, Seed: 72, Component: "10"}).Research.Components[0]
	if selected.SourceLabel != "licit" || len(selected.Nodes) != 2 || len(selected.Edges) != 2 {
		t.Fatalf("unexpected component %+v", selected)
	}
	options := ResearchOptions{Sample: 2, Seed: 42}
	first, second := run(options).Research, run(options).Research
	if !reflect.DeepEqual(first, second) || len(first.Components) != 2 {
		t.Fatalf("seed not reproducible: %+v %+v", first, second)
	}
}
