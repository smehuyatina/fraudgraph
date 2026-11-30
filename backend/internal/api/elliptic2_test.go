package api

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fraudgraph/internal/detection"
	"fraudgraph/internal/ellipticindex"
	"fraudgraph/internal/risk"
)

func TestElliptic2Neighborhood(t *testing.T) {
	server := New(t.Context(), nil, nil, nil, detection.Defaults(), risk.Defaults(), "test", "")
	routes := http.NewServeMux()
	server.Mount(routes)
	call := func(path, token string, status int, expected ...string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/elliptic2/"+path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s: got %d, want %d: %s", path, w.Code, status, w.Body.String())
		}
		for _, part := range expected {
			if !strings.Contains(w.Body.String(), part) {
				t.Fatalf("%s: missing %q in %s", path, part, w.Body.String())
			}
		}
	}
	call("index", "", http.StatusUnauthorized)
	call("index", "test", http.StatusOK, `"configured":false`)
	call("neighborhood?cluster=7", "test", http.StatusServiceUnavailable)

	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	member, err := writer.Create("background_edges.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(member, "clId1,clId2,txId\n7,9,18446744073709551615\n7,8,13\n2,7,12\n"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	source, path := filepath.Join(dir, "background.zip"), filepath.Join(dir, "index")
	if err := os.WriteFile(source, archive.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ellipticindex.Build(t.Context(), source, path, 3, nil); err != nil {
		t.Fatal(err)
	}
	index, err := ellipticindex.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer index.Close()
	server.EnableElliptic2Index(index)
	call("index", "test", http.StatusOK, `"configured":true`, `"rows":3`)
	call("neighborhood?cluster=7", "", http.StatusUnauthorized)
	call("neighborhood?cluster=7&limit=1", "test", http.StatusOK,
		`"cluster":"7"`, `"direction":"outgoing"`, `"offset":0`,
		`"edges":[{"source":"7","target":"8","transaction_id":"13"}]`, `"next_offset":1`)
	call("neighborhood?cluster=7&limit=1&offset=1", "test", http.StatusOK,
		`"offset":1`, `"edges":[{"source":"7","target":"9","transaction_id":"18446744073709551615"}]}`)
	call("neighborhood?cluster=7&direction=incoming", "test", http.StatusOK,
		`"direction":"incoming"`, `"edges":[{"source":"2","target":"7","transaction_id":"12"}]`)
	call("neighborhood?cluster=18446744073709551615", "test", http.StatusOK,
		`"cluster":"18446744073709551615"`, `"edges":[]}`)
	for _, invalid := range []string{"", "cluster=-1", "cluster=%ZZ", "cluster=18446744073709551616", "cluster=7&direction=other",
		"cluster=7&offset=-1", "cluster=7&offset=196215607", "cluster=7&limit=0", "cluster=7&limit=1025"} {
		call("neighborhood?"+invalid, "test", http.StatusBadRequest)
	}
}
