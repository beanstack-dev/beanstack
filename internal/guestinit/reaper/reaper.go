package reaper

import (
	"beanstack/internal/guestinit/logging"
	"errors"
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"
)

const superviseBackoff = 2 * time.Second

type Reaper struct {
	log     *logging.Logger
	mu      sync.Mutex
	waiters map[int]chan syscall.WaitStatus
}

func New(log *logging.Logger) *Reaper {
	return &Reaper{
		log:     log,
		waiters: make(map[int]chan syscall.WaitStatus),
	}
}

func (r *Reaper) Run() {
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

func (r *Reaper) deliver(pid int, status syscall.WaitStatus) {
	r.mu.Lock()
	defer r.mu.Unlock()

	waiter, ok := r.waiters[pid]
	if !ok {
		return
	}

	delete(r.waiters, pid)

	waiter <- status
}

func (r *Reaper) Spawn(argv []string) (int, chan syscall.WaitStatus, error) {
	return r.SpawnWith(argv, &syscall.ProcAttr{
		Dir:   "/",
		Env:   os.Environ(),
		Files: []uintptr{0, 1, 2},
	})
}

func (r *Reaper) SpawnWith(argv []string, attr *syscall.ProcAttr) (int, chan syscall.WaitStatus, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	pid, err := syscall.ForkExec(argv[0], argv, attr) //nolint:gosec // Init spawns its own binary and the workload the image declares.
	if err != nil {
		return 0, nil, fmt.Errorf("forking %s: %w", argv[0], err)
	}

	done := make(chan syscall.WaitStatus, 1)
	r.waiters[pid] = done

	return pid, done, nil
}

func (r *Reaper) Supervise(name string, argv []string) {
	log := r.log.Scoped(name)

	for {
		pid, done, err := r.Spawn(argv)
		if err != nil {
			log.Errorf("%v", err)
			time.Sleep(superviseBackoff)

			continue
		}

		log.Infof("started as pid %d", pid)

		status := <-done
		log.Warnf("%s, restarting in %s", DescribeStatus(status), superviseBackoff)

		time.Sleep(superviseBackoff)
	}
}

func DescribeStatus(status syscall.WaitStatus) string {
	if status.Signaled() {
		return fmt.Sprintf("killed by signal %d", status.Signal())
	}

	return fmt.Sprintf("exited with status %d", status.ExitStatus())
}
