package reaper

import (
	"beanstack/internal/guestinit/logging"
	"io"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	shared     *Reaper
	sharedOnce sync.Once
)

func sharedReaper() *Reaper {
	sharedOnce.Do(func() {
		shared = New(logging.New(io.Discard))
		go shared.Run()
	})

	return shared
}

func waitStatus(t *testing.T, done chan syscall.WaitStatus) syscall.WaitStatus {
	t.Helper()

	select {
	case status := <-done:
		return status

	case <-time.After(10 * time.Second):
		require.FailNow(t, "timed out waiting for an exit status")
		return 0
	}
}

func TestSpawnDeliversEveryStatusUnderChurn(t *testing.T) {
	t.Parallel()

	// arrange
	r := sharedReaper()

	const children = 64

	type outcome struct {
		status   syscall.WaitStatus
		err      error
		timedOut bool
	}

	var wg sync.WaitGroup

	outcomes := make(chan outcome, children)

	// act
	for i := 0; i < children; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			_, done, err := r.Spawn([]string{"/bin/true"})
			if err != nil {
				outcomes <- outcome{err: err}
				return
			}

			select {
			case status := <-done:
				outcomes <- outcome{status: status}

			case <-time.After(10 * time.Second):
				outcomes <- outcome{timedOut: true}
			}
		}()
	}

	wg.Wait()
	close(outcomes)

	// assert
	for o := range outcomes {
		if assert.NoError(t, o.err) && assert.False(t, o.timedOut, "timed out waiting for an exit status") {
			assert.Equal(t, 0, o.status.ExitStatus())
		}
	}
}

func TestSpawnDeliversTheExitCode(t *testing.T) {
	t.Parallel()

	// arrange
	r := sharedReaper()

	// act
	_, done, err := r.Spawn([]string{"/bin/false"})
	require.NoError(t, err)
	status := waitStatus(t, done)

	// assert
	assert.Equal(t, 1, status.ExitStatus())
}

func TestSpawnDeliversTheSignal(t *testing.T) {
	t.Parallel()

	// arrange
	r := sharedReaper()
	pid, done, err := r.Spawn([]string{"/bin/sleep", "60"})
	require.NoError(t, err)

	// act
	err = syscall.Kill(pid, syscall.SIGKILL)
	require.NoError(t, err)
	status := waitStatus(t, done)

	// assert
	require.True(t, status.Signaled(), "want a signaled status, got exit status %d", status.ExitStatus())
	assert.Equal(t, syscall.SIGKILL, status.Signal())
}
