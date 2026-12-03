package ellipticindex

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func makeZIP(t *testing.T, rows string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "source.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	writer, err := z.Create("background_edges.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(writer, "clId1,clId2,txId,feat#1\n"+rows); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLookupPaginationAcrossSparseSamples(t *testing.T) {
	var rows strings.Builder
	for transaction := range directoryStride + 3 {
		fmt.Fprintf(&rows, "7,9,%d,0\n", transaction)
	}
	// Add an exact duplicate, an earlier sort key and a self-loop, out of order.
	rows.WriteString("7,9,0,0\n2,7,20,0\n7,7,21,0\n18446744073709551615,9,72,0\n")
	target := filepath.Join(t.TempDir(), "index")
	info, err := Build(context.Background(), makeZIP(t, rows.String()), target, directoryStride+7, nil)
	if err != nil {
		t.Fatal(err)
	}
	if info.Version != 1 || info.Rows != directoryStride+7 {
		t.Fatal(info)
	}
	index, err := Open(target)
	if err != nil {
		t.Fatal(err)
	}
	defer index.Close()
	first, err := index.Lookup(7, Outgoing, 0, 3)
	if err != nil || !reflect.DeepEqual(first.Edges, []Edge{{7, 7, 21}, {7, 9, 0}, {7, 9, 0}}) || first.NextOffset == nil || *first.NextOffset != 3 {
		t.Fatal(first, err)
	}
	last, err := index.Lookup(7, Outgoing, directoryStride+2, 10)
	if err != nil || !reflect.DeepEqual(last.Edges, []Edge{{7, 9, directoryStride}, {7, 9, directoryStride + 1}, {7, 9, directoryStride + 2}}) || last.NextOffset != nil {
		t.Fatal(last, err)
	}
	incoming, err := index.Lookup(7, Incoming, 0, 2)
	if err != nil || !reflect.DeepEqual(incoming.Edges, []Edge{{2, 7, 20}, {7, 7, 21}}) || incoming.NextOffset != nil {
		t.Fatal(incoming, err)
	}
	for _, id := range []uint64{0, 8, 10} {
		page, err := index.Lookup(id, Outgoing, 0, 1)
		if err != nil || len(page.Edges) != 0 || page.NextOffset != nil {
			t.Fatal(id, page, err)
		}
	}
	page, err := index.Lookup(^uint64(0), Outgoing, 0, 1)
	if err != nil || !reflect.DeepEqual(page.Edges, []Edge{{^uint64(0), 9, 72}}) {
		t.Fatal(page, err)
	}
	if _, err := index.Lookup(7, Incoming, 0, MaxLookup+1); err == nil {
		t.Fatal("expected bounded lookup limit")
	}
}

func TestCorruptZIPNeverPublishes(t *testing.T) {
	source := makeZIP(t, "2,3,4,0\n")
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	header := bytes.LastIndex(raw, []byte("PK\x01\x02"))
	if header < 0 {
		t.Fatal("missing central directory")
	}
	raw[header+16] ^= 1
	if err := os.WriteFile(source, raw, 0600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	target := filepath.Join(root, "index")
	if _, err := Build(context.Background(), source, target, 1, nil); err == nil {
		t.Fatal("accepted a corrupt checksum")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}

func TestBuildRequiresExactRowCountAndFreshDestination(t *testing.T) {
	source := makeZIP(t, "2,3,4,0\n")
	target := filepath.Join(t.TempDir(), "index")
	for _, expectedRows := range []int64{0, 2} {
		if _, err := Build(context.Background(), source, target, expectedRows, nil); err == nil {
			t.Fatalf("accepted row count %d", expectedRows)
		}
	}
	if _, err := Build(context.Background(), source, target, 1, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(context.Background(), source, target, 1, nil); err == nil {
		t.Fatal("overwrote an existing index")
	}
}

func TestMergeRetainsEveryRun(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	if err := storeRun(a, []Edge{{4, 6, 11}, {2, 3, 7}}); err != nil {
		t.Fatal(err)
	}
	if err := storeRun(b, []Edge{{4, 5, 33}, {2, 3, 7}}); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "outgoing")
	if err := mergeRuns(context.Background(), []string{a, b}, out, 4, nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(out + ".bin")
	if err != nil || len(raw) != 4*recordBytes {
		t.Fatal(len(raw), err)
	}
	var edges []Edge
	for i := 0; i < len(raw); i += recordBytes {
		edges = append(edges, decode(raw[i:]))
	}
	if !reflect.DeepEqual(edges, []Edge{{2, 3, 7}, {2, 3, 7}, {4, 5, 33}, {4, 6, 11}}) {
		t.Fatal(edges)
	}
}
