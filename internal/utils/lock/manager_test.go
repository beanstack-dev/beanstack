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
	t.Parallel()

	// arrange
	manager := NewManager()
	id := uuid.New()
	manager.Lock(id)

	// act
	var acquired atomic.Bool

	go func() {
		manager.Lock(id)
		acquired.Store(true)
	}()

	// assert
	assert.Never(t, acquired.Load, 50*time.Millisecond, 5*time.Millisecond,
		"second Lock acquired while the key was held")

	// act
	manager.Unlock(id)

	// assert
	assert.Eventually(t, acquired.Load, time.Second, 5*time.Millisecond,
		"second Lock did not acquire after Unlock")
}

func TestLockDoesNotBlockOtherKeys(t *testing.T) {
	t.Parallel()

	// arrange
	manager := NewManager()
	manager.Lock(uuid.New())

	// act
	var acquired atomic.Bool

	go func() {
		manager.Lock(uuid.New())
		acquired.Store(true)
	}()

	// assert
	assert.Eventually(t, acquired.Load, time.Second, 5*time.Millisecond,
		"Lock on an unrelated key blocked")
}

func TestLockSerializesContendingGoroutines(t *testing.T) {
	t.Parallel()

	// arrange
	manager := NewManager()
	id := uuid.New()

	var (
		wg sync.WaitGroup
		mu sync.Mutex
	)

	inside := 0
	maxInside := 0

	// act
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

	// assert
	assert.Equal(t, 1, maxInside, "more than one goroutine held the same key at once")
	assert.Equal(t, 0, inside)
}

func TestTryLockStillReportsContention(t *testing.T) {
	t.Parallel()

	// arrange
	manager := NewManager()
	id := uuid.New()
	require.NoError(t, manager.TryLock(id))

	// act
	err := manager.TryLock(id)

	// assert
	assert.ErrorIs(t, err, LockedError)

	// act
	manager.Unlock(id)
	err = manager.TryLock(id)

	// assert
	assert.NoError(t, err)
}
