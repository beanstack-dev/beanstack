package serialqueue

import (
	"context"
	"hash/fnv"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	DefaultLots       = 1024
	DefaultMinWorkers = 2
	DefaultMaxWorkers = 128

	sampleInterval = 100 * time.Millisecond
	growAfter      = 2
	shrinkAfter    = 20
)

type Options struct {
	Lots       int
	MinWorkers int
	MaxWorkers int
}

type lotState int

const (
	lotIdle lotState = iota
	lotPending
	lotClaimed
)

type lot struct {
	mu    sync.Mutex
	state lotState
	items []func()
}

type Queue struct {
	lots  []lot
	ready chan int

	minWorkers int
	maxWorkers int

	mu      sync.Mutex
	workers int
	retire  chan struct{}

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func New(opts Options) *Queue {
	if opts.Lots <= 0 {
		opts.Lots = DefaultLots
	}

	if opts.MinWorkers <= 0 {
		opts.MinWorkers = DefaultMinWorkers
	}

	if opts.MaxWorkers < opts.MinWorkers {
		opts.MaxWorkers = DefaultMaxWorkers
	}

	if opts.MaxWorkers > opts.Lots {
		opts.MaxWorkers = opts.Lots
	}

	return &Queue{
		lots:       make([]lot, opts.Lots),
		ready:      make(chan int, opts.Lots),
		minWorkers: opts.MinWorkers,
		maxWorkers: opts.MaxWorkers,
		retire:     make(chan struct{}),
	}
}

func (q *Queue) Start() {
	q.mu.Lock()
	defer q.mu.Unlock()

	if q.cancel != nil {
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	q.cancel = cancel

	for range q.minWorkers {
		q.startWorker(ctx)
	}

	q.wg.Add(1)
	go func() {
		defer q.wg.Done()

		q.supervise(ctx)
	}()
}

func (q *Queue) Stop() {
	q.mu.Lock()
	cancel := q.cancel
	q.cancel = nil
	q.mu.Unlock()

	if cancel == nil {
		return
	}

	cancel()
	q.wg.Wait()
}

func (q *Queue) Submit(key uuid.UUID, fn func()) {
	idx := q.lotFor(key)
	l := &q.lots[idx]

	l.mu.Lock()
	l.items = append(l.items, fn)

	pending := l.state == lotIdle
	if pending {
		l.state = lotPending
	}

	l.mu.Unlock()

	if pending {
		q.ready <- idx
	}
}

func (q *Queue) lotFor(key uuid.UUID) int {
	h := fnv.New32a()
	b := key
	_, _ = h.Write(b[:])

	return int(h.Sum32() % uint32(len(q.lots))) //nolint:gosec // The lot count is a small constant.
}

func (q *Queue) startWorker(ctx context.Context) {
	q.workers++

	q.wg.Add(1)
	go func() {
		defer q.wg.Done()

		q.work(ctx)
	}()
}

func (q *Queue) work(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			q.releaseWorker()
			return

		case <-q.retire:
			q.releaseWorker()
			return

		case idx := <-q.ready:
			q.drain(idx)
		}
	}
}

func (q *Queue) releaseWorker() {
	q.mu.Lock()
	q.workers--
	q.mu.Unlock()
}

func (q *Queue) drain(idx int) {
	l := &q.lots[idx]

	l.mu.Lock()
	l.state = lotClaimed
	l.mu.Unlock()

	for {
		l.mu.Lock()
		if len(l.items) == 0 {
			l.state = lotIdle
			l.mu.Unlock()

			return
		}

		item := l.items[0]
		l.items = l.items[1:]
		l.mu.Unlock()

		item()
	}
}

func (q *Queue) supervise(ctx context.Context) {
	ticker := time.NewTicker(sampleInterval)
	defer ticker.Stop()

	var backlogged, idle int

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			waiting := len(q.ready)

			q.mu.Lock()
			workers := q.workers
			q.mu.Unlock()

			if waiting > 0 {
				backlogged++
				idle = 0
			} else {
				idle++
				backlogged = 0
			}

			if backlogged >= growAfter && workers < q.maxWorkers {
				q.mu.Lock()
				if q.cancel != nil && q.workers < q.maxWorkers {
					q.startWorker(ctx)
				}

				q.mu.Unlock()

				backlogged = 0
			}

			if idle >= shrinkAfter && workers > q.minWorkers {
				select {
				case q.retire <- struct{}{}:
				default:
				}

				idle = 0
			}
		}
	}
}
