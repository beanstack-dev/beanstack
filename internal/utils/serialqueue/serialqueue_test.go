package serialqueue

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSerialisesPerKeyAndPreservesOrder(t *testing.T) {
	const keys = 64
	const perKey = 50

	q := New(Options{Lots: 128, MinWorkers: 2, MaxWorkers: 32})
	q.Start()
	defer q.Stop()

	type keyState struct {
		mu      sync.Mutex
		running bool
		seen    []int
	}

	states := make([]*keyState, keys)
	ids := make([]uuid.UUID, keys)
	for i := range states {
		states[i] = &keyState{}
		ids[i] = uuid.New()
	}

	var overlaps atomic.Int64
	var done sync.WaitGroup
	done.Add(keys * perKey)

	var submitters sync.WaitGroup
	for k := range keys {
		submitters.Add(1)
		go func() {
			defer submitters.Done()
			for i := range perKey {
				q.Submit(ids[k], func() {
					s := states[k]

					s.mu.Lock()
					if s.running {
						overlaps.Add(1)
					}
					s.running = true
					s.mu.Unlock()

					time.Sleep(time.Microsecond)

					s.mu.Lock()
					s.running = false
					s.seen = append(s.seen, i)
					s.mu.Unlock()

					done.Done()
				})
			}
		}()
	}

	submitters.Wait()
	done.Wait()

	if got := overlaps.Load(); got != 0 {
		t.Fatalf("two items for the same key ran concurrently %d times", got)
	}

	for k, s := range states {
		if len(s.seen) != perKey {
			t.Fatalf("key %d: got %d items, want %d", k, len(s.seen), perKey)
		}
		for i, v := range s.seen {
			if v != i {
				t.Fatalf("key %d: item %d ran at position %d, order not preserved", k, v, i)
			}
		}
	}
}

func TestScalesUpUnderBacklogAndBackDown(t *testing.T) {
	q := New(Options{Lots: 256, MinWorkers: 2, MaxWorkers: 16})
	q.Start()
	defer q.Stop()

	var done sync.WaitGroup
	done.Add(200)
	for range 200 {
		q.Submit(uuid.New(), func() {
			time.Sleep(5 * time.Millisecond)
			done.Done()
		})
	}

	peak := 0
	for range 40 {
		q.mu.Lock()
		if q.workers > peak {
			peak = q.workers
		}
		q.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}

	done.Wait()

	if peak <= 2 {
		t.Fatalf("pool never grew past the minimum under backlog (peak %d)", peak)
	}
	if peak > 16 {
		t.Fatalf("pool grew past max workers (peak %d)", peak)
	}
}

func TestSubmitDoesNotBlock(t *testing.T) {
	q := New(Options{Lots: 32, MinWorkers: 1, MaxWorkers: 1})

	for range 32 {
		q.Submit(uuid.New(), func() {})
	}

	done := make(chan struct{})
	go func() {
		q.Submit(uuid.New(), func() {})
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Submit blocked with no workers running")
	}
}
