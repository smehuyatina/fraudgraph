package simulator

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"sync"
	"time"

	"fraudgraph/internal/models"
	"fraudgraph/internal/networking"
	"fraudgraph/internal/processing"
)

type Client struct {
	Address string
	Token   string
	conn    net.Conn
}

func (c *Client) Close() {
	if c.conn != nil {
		c.conn.Close()
		c.conn = nil
	}
}
func (c *Client) Send(ctx context.Context, t models.Transaction) (processing.Result, error) {
	if c.conn == nil {
		d := net.Dialer{Timeout: 2 * time.Second}
		conn, err := d.DialContext(ctx, "tcp", c.Address)
		if err != nil {
			return processing.Result{}, err
		}
		c.conn = conn
	}
	conn := c.conn
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	if err := networking.WriteFrame(conn, networking.Envelope{Token: c.Token, Transaction: t}); err != nil {
		c.Close()
		return processing.Result{}, err
	}
	raw, err := networking.ReadFrame(conn)
	if err != nil {
		c.Close()
		return processing.Result{}, err
	}
	var out processing.Result
	if err = models.Decode(bytes.NewReader(raw), &out); err != nil {
		c.Close()
	}
	return out, err
}

type State struct {
	Status string `json:"status"`
	Config Config `json:"config"`
	Sent   int    `json:"sent"`
	Error  string `json:"error,omitempty"`
}

type Simulation struct {
	ctx            context.Context
	address, token string
	control        sync.Mutex
	mu             sync.Mutex
	state          State
	cancel         context.CancelFunc
	done           chan struct{}
}

func New(ctx context.Context, address, token string) *Simulation {
	return &Simulation{ctx: ctx, address: address, token: token, state: State{Status: "stopped"}}
}

func (s *Simulation) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

func (s *Simulation) Start(c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	s.control.Lock()
	defer s.control.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Status == "running" || s.state.Status == "paused" {
		return errors.New("stop the current simulation first")
	}
	if c.StartAt.IsZero() {
		c.StartAt = time.Now().UTC().Add(-time.Hour)
	}
	var id [6]byte
	if _, err := rand.Read(id[:]); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.cancel, s.done = cancel, make(chan struct{})
	s.state = State{Status: "running", Config: c}
	go s.run(ctx, Generator{Config: c, Prefix: "sim-" + hex.EncodeToString(id[:])}, s.done)
	return nil
}

func (s *Simulation) Pause() error  { return s.transition("running", "paused") }
func (s *Simulation) Resume() error { return s.transition("paused", "running") }
func (s *Simulation) transition(from, to string) error {
	s.control.Lock()
	defer s.control.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Status != from {
		return errors.New("simulation is " + s.state.Status)
	}
	s.state.Status = to
	return nil
}

func (s *Simulation) Stop() {
	s.control.Lock()
	defer s.control.Unlock()
	s.stop()
}
func (s *Simulation) stop() {
	if s.cancel != nil {
		s.cancel()
		<-s.done
		s.cancel = nil
	}
	s.mu.Lock()
	s.state.Status = "stopped"
	s.mu.Unlock()
}

func (s *Simulation) Reset(ctx context.Context, p *processing.Processor) error {
	s.control.Lock()
	defer s.control.Unlock()
	s.stop()
	if err := p.Reset(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	s.state = State{Status: "stopped"}
	s.mu.Unlock()
	return nil
}

func (s *Simulation) run(ctx context.Context, g Generator, done chan struct{}) {
	defer close(done)
	client := Client{Address: s.address, Token: s.token}
	defer client.Close()
	ticker := time.NewTicker(time.Second / time.Duration(g.Rate))
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		state := s.State()
		if state.Status != "running" {
			continue
		}
		tx, _ := g.Next(state.Sent)
		result, err := client.Send(ctx, tx)
		s.mu.Lock()
		if err != nil {
			s.state.Error = "TCP connection failed; retrying"
		}
		if err == nil {
			s.state.Error = result.Error
			switch result.Status {
			case "accepted", "duplicate":
				s.state.Sent++
			case "rejected":
				s.state.Status = "stopped"
			}
		}
		stopped := s.state.Status == "stopped"
		s.mu.Unlock()
		if stopped {
			return
		}
	}
}
