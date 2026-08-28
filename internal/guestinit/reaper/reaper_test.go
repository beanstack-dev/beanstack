package reaper

import (
	"beanstack/internal/guestinit/logging"
	"fmt"
	"io"
	"sync"
	"syscall"
	"testing"
	"time"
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
		t.Fatal("timed out waiting for an exit status")
		return 0
	}
}

func TestSpawnDeliversEveryStatusUnderChurn(t *testing.T) {
	r := sharedReaper()

	const children = 64

	var wg sync.WaitGroup
	failures := make(chan string, children)

	for i := 0; i < children; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			_, done, err := r.Spawn([]string{"/bin/true"})
			if err != nil {
				failures <- err.Error()
				return
			}

			select {
			case status := <-done:
				if status.ExitStatus() != 0 {
					failures <- fmt.Sprintf("want exit status 0, got %d", status.ExitStatus())
				}

			case <-time.After(10 * time.Second):
				failures <- "timed out waiting for an exit status"
			}
		}()
	}

	wg.Wait()
	close(failures)

	for failure := range failures {
		t.Error(failure)
	}
}

func TestSpawnDeliversTheExitCode(t *testing.T) {
	r := sharedReaper()

	_, done, err := r.Spawn([]string{"/bin/false"})
	if err != nil {
		t.Fatal(err)
	}

	status := waitStatus(t, done)
	if status.ExitStatus() != 1 {
		t.Fatalf("want exit status 1, got %d", status.ExitStatus())
	}
}

func TestSpawnDeliversTheSignal(t *testing.T) {
	r := sharedReaper()

	pid, done, err := r.Spawn([]string{"/bin/sleep", "60"})
	if err != nil {
		t.Fatal(err)
	}

	err = syscall.Kill(pid, syscall.SIGKILL)
	if err != nil {
		t.Fatal(err)
	}

	status := waitStatus(t, done)
	if !status.Signaled() {
		t.Fatalf("want a signaled status, got exit status %d", status.ExitStatus())
	}

	if status.Signal() != syscall.SIGKILL {
		t.Fatalf("want SIGKILL, got %s", status.Signal())
	}
}
