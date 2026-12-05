package serialqueue

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSubmitSerialisesPerKeyAndPreservesOrder(t *testing.T) {
	t.Parallel()

	// arrange
	const (
		keys   = 64
		perKey = 50
	)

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

	var (
		overlaps atomic.Int64
		done     sync.WaitGroup
	)
	done.Add(keys * perKey)

	// act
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

	// assert
	require.Zero(t, overlaps.Load(), "two items for the same key ran concurrently")

	for k, s := range states {
		require.Len(t, s.seen, perKey, "key %d", k)

		for i, v := range s.seen {
			require.Equal(t, i, v, "key %d: item %d ran at position %d, order not preserved", k, v, i)
		}
	}
}

func TestPoolGrowsUnderBacklogButNotPastMaxWorkers(t *testing.T) {
	t.Parallel()

	// arrange
	q := New(Options{Lots: 256, MinWorkers: 2, MaxWorkers: 16})

	q.Start()
	defer q.Stop()

	var done sync.WaitGroup
	done.Add(200)

	// act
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

	// assert
	assert.Greater(t, peak, 2, "pool never grew past the minimum under backlog")
	assert.LessOrEqual(t, peak, 16, "pool grew past max workers")
}

func TestSubmitDoesNotBlock(t *testing.T) {
	t.Parallel()

	// arrange
	q := New(Options{Lots: 32, MinWorkers: 1, MaxWorkers: 1})
	for range 32 {
		q.Submit(uuid.New(), func() {})
	}

	// act
	done := make(chan struct{})

	go func() {
		q.Submit(uuid.New(), func() {})
		close(done)
	}()

	// assert
	select {
	case <-done:
	case <-time.After(time.Second):
		assert.Fail(t, "Submit blocked with no workers running")
	}
}
