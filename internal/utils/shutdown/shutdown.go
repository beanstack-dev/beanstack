package shutdown

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func Wait(ctx context.Context, cancel context.CancelFunc) {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGKILL)

	select {
	case <-ctx.Done():
	case <-sigs:
	}

	if cancel != nil {
		cancel()
	}

	// wait for a graceful shutdown
	time.Sleep(1 * time.Second)
}
