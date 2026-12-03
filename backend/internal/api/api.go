package api

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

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
)

type Server struct {
	background *ellipticindex.Index
	chainabuse *chainabuse.Client
	datasets   *datasets.Store
	scanner    *datasets.Scanner
	workflow   sync.Mutex
	agent      *investigation.Agent
	evaluation []byte
	ctx        context.Context
	processor  *processing.Processor
	network    *networking.Network
	simulation *simulator.Simulation
	detect     detection.Config
	risk       risk.Config
	token      string
	tcpToken   string
	limiter    *middleware.Bucket
	streams    chan struct{}
	imports    chan struct{}
	snapMu     sync.Mutex
	snap       *snapshot
	alertMu    sync.Mutex
	statuses   map[string]string
}

func New(ctx context.Context, p *processing.Processor, n *networking.Network, sim *simulator.Simulation, dc detection.Config, rc risk.Config, token, tcpToken string) *Server {
	return &Server{ctx: ctx, processor: p, network: n, simulation: sim, detect: dc, risk: rc, token: token, tcpToken: tcpToken, limiter: middleware.NewBucket(60, 120), streams: make(chan struct{}, 32), imports: make(chan struct{}, 1), statuses: make(map[string]string)}
}

func (s *Server) Mount(mux *http.ServeMux) {
	routes := http.NewServeMux()
	s.mountDatasets(routes)
	s.mountScans(routes)
	s.mountIntelligence(routes)
	s.mountElliptic2(routes)
	route := func(pattern string, h http.HandlerFunc) { routes.HandleFunc(pattern, h) }
	route("GET /api/v1/accounts", s.accounts)
	route("GET /api/v1/accounts/{id}", s.account)
	route("GET /api/v1/accounts/{id}/transactions", s.accountTransactions)
	route("GET /api/v1/accounts/{id}/risk", s.accountRisk)
	route("GET /api/v1/transactions", s.transactions)
	route("GET /api/v1/transactions/{id}", s.transaction)
	route("GET /api/v1/graph", s.graph)
	route("GET /api/v1/alerts", s.alerts)
	route("GET /api/v1/alerts/{id}", s.alerts)
	route("PATCH /api/v1/alerts/{id}", s.alertUpdate)
	route("GET /api/v1/metrics", s.metrics)
	route("GET /api/v1/evaluation", s.modelEvaluation)
	route("GET /api/v1/network", func(w http.ResponseWriter, r *http.Request) { write(w, 200, s.network.Stats()) })
	route("GET /api/v1/simulation", func(w http.ResponseWriter, r *http.Request) { write(w, 200, s.simulation.State()) })
	route("POST /api/v1/simulation/{action}", s.simulationAction)
	route("POST /api/v1/investigations", s.investigation)
	route("GET /api/v1/stream", s.stream)
	mux.Handle("/api/v1/", middleware.Deadline(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if !middleware.AllowBrowserMutation(r) {
			fail(w, http.StatusForbidden, "browser origin must match the console")
			return
		}
		token := ""
		if raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
			token = raw
		}
		if r.URL.Path == "/api/v1/stream" || strings.HasPrefix(r.URL.Path, "/api/v1/scans/") && strings.HasSuffix(r.URL.Path, "/stream") {
			for part := range strings.SplitSeq(strings.Join(r.Header.Values("Sec-WebSocket-Protocol"), ","), ",") {
				part = strings.TrimSpace(part)
				if raw, ok := strings.CutPrefix(part, "fg.token."); ok {
					if b, err := base64.RawURLEncoding.DecodeString(raw); err == nil {
						token = string(b)
					}
				}
			}
		}
		if !networking.MatchToken(s.token, token) {
			fail(w, 401, "authentication required")
			return
		}
		if !s.limiter.Allow() {
			w.Header().Set("Retry-After", "1")
			fail(w, 429, "request limit exceeded")
			return
		}
		routes.ServeHTTP(w, r)
	}), 10*time.Second))
}

func write(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}
func fail(w http.ResponseWriter, status int, message string) {
	write(w, status, map[string]string{"error": message})
}
func read(w http.ResponseWriter, r *http.Request, max int64, dst any) bool {
	if err := models.Decode(http.MaxBytesReader(w, r.Body, max), dst); err != nil {
		fail(w, 400, "invalid JSON payload")
		return false
	}
	return true
}
func page[T any](w http.ResponseWriter, r *http.Request, items []T) {
	offset, limit := 0, 50
	for key, value := range map[string]*int{"offset": &offset, "limit": &limit} {
		if raw := r.URL.Query().Get(key); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 || (key == "limit" && (n == 0 || n > 200)) {
				fail(w, 400, "invalid pagination")
				return
			}
			*value = n
		}
	}
	total := len(items)
	start := min(offset, total)
	end := min(start+limit, len(items))
	items = items[start:end]
	if items == nil {
		items = []T{}
	}
	write(w, 200, map[string]any{"items": items, "total": total, "offset": offset, "limit": limit})
}

func (s *Server) accounts(w http.ResponseWriter, r *http.Request) {
	in := s.snapshot()
	q := strings.ToLower(r.URL.Query().Get("q"))
	items := make([]account, 0, len(in.graph.Nodes))
	for _, id := range in.graph.IDs {
		if strings.Contains(strings.ToLower(id), q) {
			items = append(items, in.account(id))
		}
	}
	slices.SortStableFunc(items, func(a, b account) int { return b.Risk.Points - a.Risk.Points })
	page(w, r, items)
}

func (s *Server) account(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	in := s.snapshot()
	node := in.graph.Nodes[id]
	if node == nil {
		fail(w, 404, "account not found")
		return
	}
	peers := make([]string, 0, len(node.Peers))
	for peer := range node.Peers {
		peers = append(peers, peer)
	}
	slices.Sort(peers)
	paid, received := map[string]int64{}, map[string]int64{}
	for _, i := range node.Incoming {
		tx := in.graph.Rows[i]
		received[tx.Currency] += tx.Amount
	}
	for _, i := range node.Outgoing {
		tx := in.graph.Rows[i]
		paid[tx.Currency] += tx.Amount
	}
	write(w, 200, map[string]any{"account": in.account(id), "related_accounts": peers[:min(100, len(peers))], "detections": append([]detection.Finding{}, in.byAccount[id]...), "incoming_minor_by_currency": received, "outgoing_minor_by_currency": paid})
}
func (s *Server) accountRisk(w http.ResponseWriter, r *http.Request) {
	if score, ok := s.snapshot().scores[r.PathValue("id")]; ok {
		write(w, 200, score)
		return
	}
	fail(w, 404, "account not found")
}

type transaction struct {
	models.Transaction
	Risk   int      `json:"risk_points"`
	Level  string   `json:"risk_level"`
	Alerts []string `json:"alert_ids"`
}

func (s *snapshot) transaction(t models.Transaction) transaction {
	score := s.scores[t.Sender]
	if right := s.scores[t.Receiver]; right.Points > score.Points {
		score = right
	}
	return transaction{t, score.Points, score.Level, append([]string{}, s.byTx[t.ID]...)}
}
func (s *Server) transaction(w http.ResponseWriter, r *http.Request) {
	in := s.snapshot()
	if t, ok := in.rows[r.PathValue("id")]; ok {
		write(w, 200, in.transaction(t))
		return
	}
	fail(w, 404, "transaction not found")
}
func (s *Server) transactions(w http.ResponseWriter, r *http.Request) { s.listTransactions(w, r, "") }
func (s *Server) accountTransactions(w http.ResponseWriter, r *http.Request) {
	s.listTransactions(w, r, r.PathValue("id"))
}
func (s *Server) listTransactions(w http.ResponseWriter, r *http.Request, id string) {
	in := s.snapshot()
	ids := []int(nil)
	if id != "" {
		node := in.graph.Nodes[id]
		if node == nil {
			fail(w, 404, "account not found")
			return
		}
		ids = node.History
	}
	query := r.URL.Query()
	q := strings.ToLower(query.Get("q"))
	status, sortBy := query.Get("status"), query.Get("sort")
	items := make([]transaction, 0)
	add := func(t models.Transaction) {
		if (status != "" && status != t.Status) || !strings.Contains(strings.ToLower(t.ID+" "+t.Sender+" "+t.Receiver), q) {
			return
		}
		score := max(in.scores[t.Sender].Points, in.scores[t.Receiver].Points)
		items = append(items, transaction{t, score, s.risk.Level(score), in.byTx[t.ID]})
	}
	if id == "" {
		for i := len(in.graph.Rows) - 1; i >= 0; i-- {
			add(in.graph.Rows[i])
		}
	} else {
		for i := len(ids) - 1; i >= 0; i-- {
			add(in.graph.Rows[ids[i]])
		}
	}
	switch sortBy {
	case "", "time":
	case "amount":
		slices.SortStableFunc(items, func(a, b transaction) int {
			if a.Currency != b.Currency {
				return cmp.Compare(a.Currency, b.Currency)
			}
			return cmp.Compare(b.Amount, a.Amount)
		})
	case "risk":
		slices.SortStableFunc(items, func(a, b transaction) int { return b.Risk - a.Risk })
	default:
		fail(w, 400, "invalid transaction sort")
		return
	}
	page(w, r, items)
}

type alert struct {
	detection.Finding
	Severity string `json:"severity"`
	Status   string `json:"status"`
}

func (s *Server) alerts(w http.ResponseWriter, r *http.Request) {
	in := s.snapshot()
	s.alertMu.Lock()
	out := make([]alert, 0, len(in.findings))
	for _, f := range in.findings {
		if id := r.PathValue("id"); id != "" && f.ID != id {
			continue
		}
		severity := 0
		for _, id := range f.Accounts {
			severity = max(severity, in.scores[id].Points)
		}
		status := s.statuses[f.ID]
		if status == "" {
			status = "open"
		}
		if filter := r.URL.Query().Get("status"); filter != "" && filter != status {
			continue
		}
		out = append(out, alert{f, s.risk.Level(severity), status})
	}
	s.alertMu.Unlock()
	if r.PathValue("id") != "" && len(out) == 0 {
		fail(w, 404, "alert not found")
		return
	}
	page(w, r, out)
}
func (s *Server) alertUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Status string `json:"status"`
	}
	if !read(w, r, 512, &body) {
		return
	}
	if !slices.Contains([]string{"open", "investigating", "resolved"}, body.Status) {
		fail(w, 400, "invalid alert status")
		return
	}
	s.workflow.Lock()
	defer s.workflow.Unlock()
	in := s.snapshot()
	if !slices.ContainsFunc(in.findings, func(f detection.Finding) bool { return f.ID == id }) {
		fail(w, 404, "alert not found")
		return
	}
	s.alertMu.Lock()
	if len(s.statuses) >= 1000 {
		clear(s.statuses)
	}
	s.statuses[id] = body.Status
	s.alertMu.Unlock()
	write(w, 200, body)
}

func (s *Server) metrics(w http.ResponseWriter, r *http.Request) {
	m := s.snapshot().metrics
	n := s.network.Stats()
	write(w, 200, struct {
		metrics
		TPS float64 `json:"transactions_per_second"`
	}{m, n.Throughput})
}
func (s *Server) simulationAction(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	var err error
	switch action {
	case "start":
		var c simulator.Config
		if !read(w, r, 4096, &c) {
			return
		}
		err = s.simulation.Start(c)
	case "stop":
		s.simulation.Stop()
	case "pause":
		err = s.simulation.Pause()
	case "resume":
		err = s.simulation.Resume()
	case "reset":
		s.workflow.Lock()
		defer s.workflow.Unlock()
		select {
		case s.imports <- struct{}{}:
			defer func() { <-s.imports }()
		default:
			fail(w, 409, "import is active")
			return
		}
		err = s.simulation.Reset(r.Context(), s.processor)
		if err == nil {
			s.alertMu.Lock()
			clear(s.statuses)
			s.alertMu.Unlock()
		}
	case "import":
		s.importRows(w, r)
		return
	default:
		fail(w, 404, "action not found")
		return
	}
	if err != nil {
		status := 400
		if errors.Is(err, processing.ErrStorage) {
			status = 503
		}
		fail(w, status, err.Error())
		return
	}
	write(w, 200, s.simulation.State())
}
func (s *Server) importRows(w http.ResponseWriter, r *http.Request) {
	select {
	case s.imports <- struct{}{}:
		defer func() { <-s.imports }()
	default:
		fail(w, 409, "import is active")
		return
	}
	rows, err := simulator.ReadImport(http.MaxBytesReader(w, r.Body, 1<<20), r.URL.Query().Get("format"))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	client := simulator.Client{Address: s.network.ClientAddress(), Token: s.tcpToken}
	defer client.Close()
	out := make([]processing.Result, 0, len(rows))
	for _, tx := range rows {
		ack, err := client.Send(r.Context(), tx)
		if err != nil {
			write(w, 503, map[string]any{"error": "TCP ingestion interrupted; retry with unchanged IDs", "results": out})
			return
		}
		out = append(out, ack)
	}
	write(w, 200, map[string]any{"results": out})
}

func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	select {
	case s.streams <- struct{}{}:
		defer func() { <-s.streams }()
	default:
		fail(w, 429, "stream limit reached")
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
		ping, cancel := context.WithTimeout(ctx, 2*time.Second)
		err = wsjson.Write(ping, conn, map[string]any{"type": "snapshot", "revision": s.processor.Revision(), "network": s.network.Stats()})
		cancel()
		if err != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-s.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
