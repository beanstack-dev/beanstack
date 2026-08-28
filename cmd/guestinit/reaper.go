package main

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"
)

const superviseBackoff = 2 * time.Second

type reaper struct {
	mu      sync.Mutex
	waiters map[int]chan syscall.WaitStatus
}

func newReaper() *reaper {
	return &reaper{
		waiters: make(map[int]chan syscall.WaitStatus),
	}
}

func (r *reaper) run() {
	for {
		var status syscall.WaitStatus

		pid, err := syscall.Wait4(-1, &status, 0, nil)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			time.Sleep(time.Second)
			continue
		}

		if pid <= 0 {
			continue
		}

		r.deliver(pid, status)
	}
}

func (r *reaper) deliver(pid int, status syscall.WaitStatus) {
	r.mu.Lock()
	defer r.mu.Unlock()

	waiter, ok := r.waiters[pid]
	if !ok {
		return
	}

	delete(r.waiters, pid)
	waiter <- status
}

func (r *reaper) spawn(argv []string) (int, chan syscall.WaitStatus, error) {
	return r.spawnWith(argv, &syscall.ProcAttr{
		Dir:   "/",
		Env:   os.Environ(),
		Files: []uintptr{0, 1, 2},
	})
}

func (r *reaper) spawnWith(argv []string, attr *syscall.ProcAttr) (int, chan syscall.WaitStatus, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	pid, err := syscall.ForkExec(argv[0], argv, attr)
	if err != nil {
		return 0, nil, fmt.Errorf("forking %s: %w", argv[0], err)
	}

	done := make(chan syscall.WaitStatus, 1)
	r.waiters[pid] = done

	return pid, done, nil
}

func (r *reaper) supervise(name string, argv []string) {
	for {
		pid, done, err := r.spawn(argv)
		if err != nil {
			logf("%s: %v", name, err)
			time.Sleep(superviseBackoff)
			continue
		}

		logf("%s: started as pid %d", name, pid)

		status := <-done
		logf("%s: %s, restarting in %s", name, describeStatus(status), superviseBackoff)

		time.Sleep(superviseBackoff)
	}
}

func describeStatus(status syscall.WaitStatus) string {
	if status.Signaled() {
		return fmt.Sprintf("killed by signal %d", status.Signal())
	}

	return fmt.Sprintf("exited with status %d", status.ExitStatus())
}
