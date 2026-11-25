package processing

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"fraudgraph/internal/models"
)

var (
	ErrBusy     = errors.New("ingestion queue full")
	ErrCapacity = errors.New("transaction capacity reached")
	ErrConflict = errors.New("transaction ID already used for different data")
	ErrStorage  = errors.New("storage unavailable")
)

type Store interface {
	Load(context.Context, int) ([]models.Transaction, error)
	Insert(context.Context, models.Transaction) error
	Reset(context.Context) error
}

type Result struct {
	Status string `json:"status"`
	ID     string `json:"id,omitempty"`
	Error  string `json:"error,omitempty"`
}

var ErrReset = errors.New("dataset reset while event was waiting")

type task struct {
	generation uint64
	t          models.Transaction
	reply      chan outcome
}

type outcome struct {
	result Result
	err    error
}

type Processor struct {
	generation atomic.Uint64
	workers    sync.WaitGroup
	ctx        context.Context
	store      Store
	limit      int
	queue      chan task
	mu         sync.RWMutex
	rows       []models.Transaction
	ids        map[string]int
	revision   atomic.Uint64
	active     atomic.Int64
	committed  atomic.Uint64
	latencyNS  atomic.Uint64
}

func New(ctx context.Context, workers, queue, limit int, store Store) (*Processor, error) {
	return NewWithReplay(ctx, ctx, workers, queue, limit, store)
}

func NewWithReplay(ctx, replay context.Context, workers, queue, limit int, store Store) (*Processor, error) {
	p := &Processor{ctx: ctx, store: store, limit: limit, queue: make(chan task, queue), ids: make(map[string]int)}
	if store != nil {
		rows, err := store.Load(replay, limit)
		if err != nil {
			return nil, err
		}
		for _, t := range rows {
			p.append(t)
		}
	}
	for range workers {
		p.workers.Go(p.work)
	}
	return p, nil
}

func (p *Processor) work() {
	for {
		select {
		case <-p.ctx.Done():
			return
		case job := <-p.queue:
			p.active.Add(1)
			start := time.Now()
			result, err := p.commit(job.t, job.generation)
			if result.Status == "accepted" {
				p.latencyNS.Add(uint64(time.Since(start)))
				p.committed.Add(1)
			}
			p.active.Add(-1)
			job.reply <- outcome{result, err}
		}
	}
}

func (p *Processor) Submit(ctx context.Context, t models.Transaction) (Result, error) {
	if err := t.Validate(); err != nil {
		return Result{}, err
	}
	t.Timestamp = t.Timestamp.UTC()
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	job := task{p.generation.Load(), t, make(chan outcome, 1)}
	select {
	case <-p.ctx.Done():
		return Result{}, p.ctx.Err()
	case p.queue <- job:
	default:
		return Result{}, ErrBusy
	}
	select {
	case <-ctx.Done():
		return Result{}, ctx.Err()
	case <-p.ctx.Done():
		return Result{}, p.ctx.Err()
	case out := <-job.reply:
		return out.result, out.err
	}
}

func (p *Processor) commit(t models.Transaction, generation uint64) (Result, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if generation != p.generation.Load() {
		return Result{}, ErrReset
	}
	if i, ok := p.ids[t.ID]; ok {
		if p.rows[i] != t {
			return Result{}, ErrConflict
		}
		return Result{Status: "duplicate", ID: t.ID}, nil
	}
	if len(p.rows) >= p.limit {
		return Result{}, ErrCapacity
	}
	if p.store != nil {
		ctx, cancel := context.WithTimeout(p.ctx, 3*time.Second)
		defer cancel()
		if err := p.store.Insert(ctx, t); err != nil {
			return Result{}, ErrStorage
		}
	}
	p.append(t)
	return Result{Status: "accepted", ID: t.ID}, nil
}

func (p *Processor) append(t models.Transaction) {
	t.Timestamp = t.Timestamp.UTC()
	p.ids[t.ID] = len(p.rows)
	p.rows = append(p.rows, t)
	p.revision.Add(1)
}

func (p *Processor) Snapshot() ([]models.Transaction, uint64) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return append([]models.Transaction{}, p.rows...), p.revision.Load()
}
func (p *Processor) Revision() uint64 { return p.revision.Load() }

func (p *Processor) Reset(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.store != nil {
		if err := p.store.Reset(ctx); err != nil {
			return ErrStorage
		}
	}
	p.generation.Add(1)
	p.rows = nil
	p.ids = make(map[string]int)
	p.revision.Add(1)
	return nil
}

type Activity struct {
	Active    int64   `json:"active_workers"`
	Queued    int     `json:"queued"`
	Committed uint64  `json:"committed"`
	LatencyMS float64 `json:"processing_latency_ms"`
}

func (p *Processor) Activity() Activity {
	count := p.committed.Load()
	a := Activity{Active: p.active.Load(), Queued: len(p.queue), Committed: count}
	if count != 0 {
		a.LatencyMS = float64(p.latencyNS.Load()) / float64(count) / 1e6
	}
	return a
}

func (p *Processor) Wait() { p.workers.Wait() }
