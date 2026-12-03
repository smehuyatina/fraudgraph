package networking

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"fraudgraph/internal/models"
	"fraudgraph/internal/processing"
)

const MaxFrame = 8192
const udpWindow = 128

type Envelope struct {
	Token       string             `json:"token,omitempty"`
	Transaction models.Transaction `json:"transaction"`
}
type Telemetry struct {
	Stream     string  `json:"stream"`
	Sequence   uint64  `json:"sequence"`
	Latency    float64 `json:"latency_ms"`
	Throughput float64 `json:"transactions_per_second"`
	Workers    int64   `json:"active_workers"`
	Healthy    bool    `json:"healthy"`
}

type sequence struct {
	high    uint64
	missing map[uint64]bool
}

type Network struct {
	throughput  atomic.Uint64
	TCP         net.Listener
	UDP         *net.UDPConn
	p           *processing.Processor
	token       string
	wg          sync.WaitGroup
	connections atomic.Int64
	tcpMu       sync.Mutex
	tcpStats    TCPStats
	tcpNext     int
	failures    atomic.Uint64
	packets     atomic.Uint64
	mu          sync.Mutex
	streams     map[string]*sequence
	expected    uint64
	lost        uint64
	reordered   uint64
	last        Telemetry
	lastAt      time.Time
}

func Start(ctx context.Context, tcpAddr, udpAddr, token string, p *processing.Processor) (*Network, error) {
	tcp, err := net.Listen("tcp", tcpAddr)
	if err != nil {
		return nil, err
	}
	addr, err := net.ResolveUDPAddr("udp", udpAddr)
	if err != nil {
		tcp.Close()
		return nil, err
	}
	udp, err := net.ListenUDP("udp", addr)
	if err != nil {
		tcp.Close()
		return nil, err
	}
	n := &Network{TCP: tcp, UDP: udp, p: p, token: token, streams: make(map[string]*sequence), tcpStats: TCPStats{Listening: true, Port: tcp.Addr().(*net.TCPAddr).Port}}
	context.AfterFunc(ctx, func() { tcp.Close(); udp.Close() })
	n.wg.Go(func() { n.serveTCP(ctx) })
	n.wg.Go(func() { n.serveUDP(ctx) })
	return n, nil
}

func (n *Network) Wait() { n.wg.Wait() }

func (n *Network) serveTCP(ctx context.Context) {
	defer func() {
		n.tcpMu.Lock()
		n.tcpStats.Listening = false
		n.tcpMu.Unlock()
	}()
	slots := make(chan struct{}, 128)
	for {
		c, err := n.TCP.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}
			n.failures.Add(1)
			time.Sleep(100 * time.Millisecond)
			continue
		}
		select {
		case slots <- struct{}{}:
			n.connections.Add(1)
			n.observeTCP("connected", "")
			n.wg.Go(func() {
				defer func() {
					<-slots
					n.connections.Add(-1)
					c.Close()
					n.observeTCP("disconnected", "")
				}()
				stop := context.AfterFunc(ctx, func() { c.Close() })
				defer stop()
				n.client(ctx, c)
			})
		default:
			n.failures.Add(1)
			n.observeTCP("connection_limit", "")
			c.Close()
		}
	}
}

func (n *Network) client(ctx context.Context, c net.Conn) {
	for {
		c.SetReadDeadline(time.Now().Add(15 * time.Second))
		raw, err := ReadFrame(c)
		if err != nil {
			if !errors.Is(err, io.EOF) && ctx.Err() == nil {
				n.failures.Add(1)
				n.observeTCP("read_error", "")
			}
			return
		}
		var in Envelope
		r := processing.Result{Status: "rejected"}
		switch {
		case models.Decode(bytes.NewReader(raw), &in) != nil:
			r.Error = "invalid JSON envelope"
		case !MatchToken(n.token, in.Token):
			r.Error = "unauthorized"
		default:
			wait, cancel := context.WithTimeout(ctx, 5*time.Second)
			result, err := n.p.Submit(wait, in.Transaction)
			cancel()
			if err == nil {
				r = result
			} else {
				r.Error = err.Error()
				r.ID = in.Transaction.ID
				if errors.Is(err, processing.ErrBusy) || errors.Is(err, processing.ErrStorage) || errors.Is(err, context.DeadlineExceeded) {
					r.Status = "retry"
				}
			}
		}
		if r.Error != "" {
			n.failures.Add(1)
		}
		n.observeTCP(r.Status, r.ID)
		c.SetWriteDeadline(time.Now().Add(3 * time.Second))
		if WriteFrame(c, r) != nil {
			n.failures.Add(1)
			n.observeTCP("ack_write_error", r.ID)
			return
		}
	}
}

func MatchToken(expected, actual string) bool {
	a, b := sha256.Sum256([]byte(expected)), sha256.Sum256([]byte(actual))
	return expected == "" || subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

func ReadFrame(r io.Reader) ([]byte, error) {
	var h [4]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return nil, err
	}
	size := binary.BigEndian.Uint32(h[:])
	if size == 0 || size > MaxFrame {
		return nil, errors.New("invalid frame size")
	}
	raw := make([]byte, size)
	_, err := io.ReadFull(r, raw)
	return raw, err
}

func WriteFrame(w io.Writer, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(raw) > MaxFrame {
		return errors.New("frame exceeds limit")
	}
	frame := make([]byte, 4, len(raw)+4)
	binary.BigEndian.PutUint32(frame, uint32(len(raw)))
	frame = append(frame, raw...)
	size, err := w.Write(frame)
	if err == nil && size != len(frame) {
		return io.ErrShortWrite
	}
	return err
}

func (n *Network) serveUDP(ctx context.Context) {
	var buffer [1025]byte
	for {
		size, _, err := n.UDP.ReadFromUDP(buffer[:])
		if err != nil {
			if ctx.Err() == nil {
				slog.Warn("telemetry listener closed", "error", err)
			}
			return
		}
		n.packets.Add(1)
		var p Telemetry
		if size > 1024 || models.Decode(bytes.NewReader(buffer[:size]), &p) != nil || !models.ValidID(p.Stream) || p.Sequence == 0 || p.Sequence > 1_000_000_000 || math.IsNaN(p.Latency) || p.Latency < 0 || p.Latency > 60_000 || p.Throughput < 0 || p.Throughput > 1e7 || p.Workers < 0 || p.Workers > 4096 {
			n.failures.Add(1)
			continue
		}
		n.observe(p)
	}
}

func (n *Network) observe(p Telemetry) {
	n.mu.Lock()
	defer n.mu.Unlock()
	s := n.streams[p.Stream]
	if s == nil {
		if len(n.streams) >= 64 {
			n.failures.Add(1)
			return
		}
		s = &sequence{missing: make(map[uint64]bool)}
		n.streams[p.Stream] = s
	}
	if p.Sequence <= s.high {
		if p.Sequence < s.high {
			n.reordered++
		}
		if s.missing[p.Sequence] {
			delete(s.missing, p.Sequence)
			n.lost--
		}
		return
	}
	delta := p.Sequence - s.high
	n.expected += delta
	n.lost += delta - 1
	start := s.high + 1
	if p.Sequence > udpWindow {
		floor := p.Sequence - udpWindow
		start = max(start, floor)
		for missing := range s.missing {
			if missing < floor {
				delete(s.missing, missing)
			}
		}
	}
	for i := start; i < p.Sequence; i++ {
		s.missing[i] = true
	}
	s.high = p.Sequence
	n.last = p
	n.lastAt = time.Now()
}

type Stats struct {
	Throughput  float64 `json:"transactions_per_second"`
	Connections int64   `json:"tcp_connections"`
	TCPStats
	Packets   uint64     `json:"udp_packets_received"`
	Expected  uint64     `json:"udp_expected"`
	Lost      uint64     `json:"udp_missing"`
	Loss      float64    `json:"udp_loss_percent"`
	Reordered uint64     `json:"udp_out_of_order"`
	Errors    uint64     `json:"network_errors"`
	Last      Telemetry  `json:"telemetry"`
	LastAt    *time.Time `json:"telemetry_received_at"`
	processing.Activity
}

func (n *Network) Stats() Stats {
	n.mu.Lock()
	defer n.mu.Unlock()
	s := Stats{Throughput: math.Float64frombits(n.throughput.Load()), Connections: n.connections.Load(), TCPStats: n.snapshotTCP(), Packets: n.packets.Load(), Expected: n.expected, Lost: n.lost, Reordered: n.reordered, Errors: n.failures.Load(), Last: n.last, Activity: n.p.Activity()}
	if n.expected > 0 {
		s.Loss = 100 * float64(n.lost) / float64(n.expected)
	}
	if !n.lastAt.IsZero() {
		at := n.lastAt
		s.LastAt = &at
	}
	return s
}

func (n *Network) EmitLocalTelemetry(ctx context.Context) {
	host, port, _ := net.SplitHostPort(n.UDP.LocalAddr().String())
	if host == "" || host == "::" {
		host = "::1"
	}
	if host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	conn, err := net.Dial("udp", net.JoinHostPort(host, port))
	if err != nil {
		slog.Warn("local telemetry disabled", "error", err)
		return
	}
	defer conn.Close()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	var stream [8]byte
	rand.Read(stream[:])
	p := Telemetry{Stream: hex.EncodeToString(stream[:]), Healthy: true}
	prev := n.p.Activity().Committed
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			a := n.p.Activity()
			p.Sequence++
			p.Workers = a.Active
			p.Latency = a.LatencyMS
			p.Throughput = float64(a.Committed-prev) / now.Sub(last).Seconds()
			n.throughput.Store(math.Float64bits(p.Throughput))
			prev = a.Committed
			last = now
			raw, _ := json.Marshal(p)
			conn.SetWriteDeadline(time.Now().Add(time.Second))
			conn.Write(raw)
		}
	}
}

func (n *Network) ClientAddress() string {
	host, port, _ := net.SplitHostPort(n.TCP.Addr().String())
	switch host {
	case "", "::":
		host = "::1"
	case "0.0.0.0":
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}
