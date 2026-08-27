package lock

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLockBlocksUntilUnlock(t *testing.T) {
	manager := NewManager()
	id := uuid.New()

	manager.Lock(id)

	var acquired atomic.Bool
	go func() {
		manager.Lock(id)
		acquired.Store(true)
	}()

	assert.Never(t, acquired.Load, 50*time.Millisecond, 5*time.Millisecond,
		"second Lock acquired while the key was held")

	manager.Unlock(id)

	assert.Eventually(t, acquired.Load, time.Second, 5*time.Millisecond,
		"second Lock did not acquire after Unlock")
}

func TestLockDoesNotBlockOtherKeys(t *testing.T) {
	manager := NewManager()

	manager.Lock(uuid.New())

	var acquired atomic.Bool
	go func() {
		manager.Lock(uuid.New())
		acquired.Store(true)
	}()

	assert.Eventually(t, acquired.Load, time.Second, 5*time.Millisecond,
		"Lock on an unrelated key blocked")
}

func TestLockSerializesContendingGoroutines(t *testing.T) {
	manager := NewManager()
	id := uuid.New()

	var wg sync.WaitGroup
	var mu sync.Mutex
	inside := 0
	maxInside := 0

	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()

			manager.Lock(id)
			defer manager.Unlock(id)

			mu.Lock()
			inside++
			maxInside = max(maxInside, inside)
			mu.Unlock()

			time.Sleep(time.Millisecond)

			mu.Lock()
			inside--
			mu.Unlock()
		}()
	}

	wg.Wait()

	assert.Equal(t, 1, maxInside, "more than one goroutine held the same key at once")
	assert.Equal(t, 0, inside)
}

func TestTryLockStillReportsContention(t *testing.T) {
	manager := NewManager()
	id := uuid.New()

	require.NoError(t, manager.TryLock(id))
	assert.ErrorIs(t, manager.TryLock(id), LockedError)

	manager.Unlock(id)

	assert.NoError(t, manager.TryLock(id))
}
