package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fraudgraph/internal/datasets"
	"fraudgraph/internal/detection"
	"fraudgraph/internal/risk"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestScanStreamAuthAndCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	root := filepath.Join(t.TempDir(), "store")
	disk, err := datasets.Open(root, "", 16<<20, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer disk.Close()
	paused, pause := context.WithCancel(ctx)
	pause()
	queue, err := disk.StartScans(paused, 1, detection.Defaults(), risk.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	server := New(ctx, nil, nil, nil, detection.Defaults(), risk.Defaults(), "test", "")
	server.EnableDatasets(disk, queue)
	routes := http.NewServeMux()
	server.Mount(routes)
	host := httptest.NewServer(routes)
	defer host.Close()

	call := func(method, path, payload string, offset string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(payload))
		r.Header.Set("Authorization", "Bearer test")
		r.Header.Set("Upload-Offset", offset)
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return w
	}
	var uploaded datasets.Dataset
	w := call("POST", "/api/v1/datasets/upload", `{"name":"sample","files":[{"name":"sample.csv","size":8}]}`, "", 201)
	if err := json.Unmarshal(w.Body.Bytes(), &uploaded); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/datasets/" + uploaded.ID
	call("PUT", path+"/files/0", "a,b\nx,y\n", "0", 200)
	call("POST", path+"/validate", "", "", 200)
	w = call("POST", "/api/v1/scans", `{"dataset_id":"`+uploaded.ID+`","profile":"quick"}`, "", 202)
	var job datasets.Scan
	if err := json.Unmarshal(w.Body.Bytes(), &job); err != nil {
		t.Fatal(err)
	}
	scanPath := "/api/v1/scans/" + job.ID
	url := strings.Replace(host.URL, "http:", "ws:", 1) + scanPath + "/stream"
	if conn, resp, err := websocket.Dial(ctx, url, nil); err == nil || resp == nil || resp.StatusCode != 401 {
		if conn != nil {
			conn.CloseNow()
		}
		t.Fatalf("unauthorized: %+v %v", resp, err)
	}
	conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{Subprotocols: []string{"fg.v1", "fg.token.dGVzdA"}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	if err := wsjson.Read(ctx, conn, &job); err != nil || job.Status != "queued" {
		t.Fatalf("%+v %v", job, err)
	}
	call("POST", scanPath+"/cancel", "", "", 200)
	if err := wsjson.Read(ctx, conn, &job); err != nil || job.Status != "cancelled" {
		t.Fatalf("%+v %v", job, err)
	}
}

func TestExportNeutralizesFormulaCells(t *testing.T) {
	for _, tc := range []string{"=1+1", " +1", "\ttext", "＠SUM(1)"} {
		if csvCell(tc) != "'"+tc {
			t.Fatalf("unsafe cell %q", tc)
		}
	}
	if csvCell("account-10") != "account-10" {
		t.Fatal("normal account changed")
	}
}
