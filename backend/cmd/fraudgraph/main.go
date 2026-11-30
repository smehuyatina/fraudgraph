package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"fraudgraph/internal/api"
	"fraudgraph/internal/chainabuse"
	"fraudgraph/internal/datasets"
	"fraudgraph/internal/detection"
	"fraudgraph/internal/ellipticindex"
	"fraudgraph/internal/investigation"
	"fraudgraph/internal/middleware"
	"fraudgraph/internal/models"
	"fraudgraph/internal/networking"
	"fraudgraph/internal/processing"
	"fraudgraph/internal/risk"
	"fraudgraph/internal/simulator"
	"fraudgraph/internal/storage"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("fraudgraph stopped", "error", err)
		os.Exit(1)
	}
}
func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	httpAddr := setting("FG_HTTP_ADDR", "127.0.0.1:8080")
	tcpAddr := setting("FG_TCP_ADDR", "127.0.0.1:9090")
	udpAddr := setting("FG_UDP_ADDR", "127.0.0.1:9091")
	apiToken, tcpToken := os.Getenv("FG_API_TOKEN"), os.Getenv("FG_TCP_TOKEN")
	if len(apiToken) > 256 || len(tcpToken) > 256 {
		return errors.New("HTTP and TCP tokens must be at most 256 bytes")
	}
	if (!loopback(httpAddr) && len(apiToken) < 24) || (!loopback(tcpAddr) && len(tcpToken) < 24) {
		return errors.New("non-loopback HTTP and TCP require their respective tokens of at least 24 bytes")
	}
	webRoot := os.Getenv("FG_WEB_ROOT")
	var background *ellipticindex.Index
	if path := os.Getenv("FG_ELLIPTIC2_INDEX"); path != "" {
		if !loopback(httpAddr) {
			return errors.New("FG_ELLIPTIC2_INDEX requires a loopback HTTP listener")
		}
		index, err := openBackgroundIndex(path, webRoot)
		if err != nil {
			return fmt.Errorf("FG_ELLIPTIC2_INDEX: %w", err)
		}
		defer index.Close()
		background = index
	}
	rc, dc := risk.Defaults(), detection.Defaults()
	if raw := os.Getenv("FG_RISK_CONFIG"); raw != "" {
		if err := models.Decode(strings.NewReader(raw), &rc); err != nil {
			return errors.New("invalid FG_RISK_CONFIG")
		}
	}
	if raw := os.Getenv("FG_DETECTION_CONFIG"); raw != "" {
		if err := models.Decode(strings.NewReader(raw), &dc); err != nil {
			return errors.New("invalid FG_DETECTION_CONFIG")
		}
	}
	if err := rc.Validate(); err != nil {
		return err
	}
	if err := dc.Validate(); err != nil {
		return err
	}
	var store processing.Store
	if uri := os.Getenv("FG_DATABASE_URL"); uri != "" {
		connect, cancel := context.WithTimeout(ctx, 8*time.Second)
		pg, openErr := storage.Open(connect, uri)
		cancel()
		if openErr != nil {
			return openErr
		}
		store = pg
		defer func() {
			closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			pg.Close(closeCtx)
		}()
	}
	replay, cancelReplay := context.WithTimeout(ctx, 20*time.Second)
	defer cancelReplay()
	p, err := processing.NewWithReplay(ctx, replay, 4, 128, 50000, store)
	if err != nil {
		return err
	}
	cancelReplay()
	defer func() { stop(); p.Wait() }()
	n, err := networking.Start(ctx, tcpAddr, udpAddr, tcpToken, p)
	if err != nil {
		return err
	}
	defer func() { stop(); n.Wait() }()
	go n.EmitLocalTelemetry(ctx)
	sim := simulator.New(ctx, n.ClientAddress(), tcpToken)
	defer sim.Stop()
	mux := http.NewServeMux()
	handler := api.New(ctx, p, n, sim, dc, rc, apiToken, tcpToken)
	handler.EnableElliptic2Index(background)
	if err := handler.LoadEvaluation(setting("FG_MODEL_REPORT", "../datasets/model-evaluation.json")); err != nil {
		slog.Warn("model evaluation unavailable", "error", err)
	}
	agent, agentErr := investigation.New(setting("FG_OLLAMA_URL", "http://127.0.0.1:11434"), os.Getenv("FG_OLLAMA_MODEL"))
	if agentErr != nil {
		slog.Warn("local investigation assistant unavailable", "error", agentErr)
	}
	if root := os.Getenv("FG_DATASET_ROOT"); root != "" {
		if !loopback(httpAddr) {
			return errors.New("dataset storage requires a loopback HTTP listener")
		}
		limit, limitErr := strconv.ParseInt(setting("FG_DATASET_LIMIT_BYTES", "1073741824"), 10, 64)
		reserve, reserveErr := strconv.ParseInt(setting("FG_DATASET_RESERVE_BYTES", "268435456"), 10, 64)
		if limitErr != nil || reserveErr != nil || limit > 1<<40 || reserve > 1<<40 {
			return errors.New("invalid dataset storage limits")
		}
		store, err := datasets.Open(root, webRoot, limit, reserve)
		if err != nil {
			return err
		}
		defer store.Close()
		workers, err := strconv.Atoi(setting("FG_SCAN_WORKERS", "1"))
		if err != nil {
			return errors.New("invalid FG_SCAN_WORKERS")
		}
		scanner, err := store.StartScans(ctx, workers, dc, rc)
		if err != nil {
			return err
		}
		handler.EnableDatasets(store, scanner)
		quota, err := strconv.Atoi(setting("FG_CHAINABUSE_MONTHLY_BUDGET", "10"))
		if err != nil {
			return errors.New("invalid FG_CHAINABUSE_MONTHLY_BUDGET")
		}
		intelligence, err := chainabuse.Open(os.Getenv("CHAINABUSE_API_KEY"), store.StateDirectory(), quota)
		if err != nil {
			return err
		}
		handler.EnableChainabuse(intelligence)
	}
	handler.EnableInvestigations(agent)
	handler.Mount(mux)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})
	if webRoot != "" {
		mux.Handle("/", middleware.Static(http.FileServer(http.Dir(webRoot))))
	}
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 12 * time.Second, WriteTimeout: 52 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	listener, err := net.Listen("tcp", httpAddr)
	if err != nil {
		return err
	}
	slog.Info("fraudgraph ready", "http", listener.Addr(), "tcp", n.TCP.Addr(), "udp", n.UDP.LocalAddr())
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func openBackgroundIndex(path, webRoot string) (*ellipticindex.Index, error) {
	if webRoot != "" {
		indexRoot, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		indexRoot, err = filepath.EvalSymlinks(indexRoot)
		if err != nil {
			return nil, err
		}
		public, err := os.Stat(webRoot)
		if err != nil {
			return nil, err
		}
		for dir := indexRoot; ; dir = filepath.Dir(dir) {
			info, err := os.Stat(dir)
			if err != nil {
				return nil, err
			}
			if os.SameFile(public, info) {
				return nil, errors.New("Elliptic2 index must be outside the static directory")
			}
			if filepath.Dir(dir) == dir {
				break
			}
		}
		path = indexRoot
	}
	return ellipticindex.Open(path)
}

func setting(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
func loopback(address string) bool {
	host, _, err := net.SplitHostPort(address)
	return err == nil && (host == "localhost" || net.ParseIP(host).IsLoopback())
}
