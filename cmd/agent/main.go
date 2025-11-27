package main

import (
	"beanstack/internal/agent/api"
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err := api.StartGrpc(ctx, "0.0.0.0", 4545)
	if err != nil {
		panic(err)
	}

	println("Agent started")

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGKILL)

	<-sigs
	cancel()

	// wait for a graceful shutdown
	time.Sleep(1 * time.Second)
}
