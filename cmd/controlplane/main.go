package main

import (
	"beanstack/internal/controlplane/args"
	"beanstack/internal/controlplane/config"
	"fmt"
)

func main() {
	args.Parse()
	err := config.Init()
	if err != nil {
		panic(fmt.Errorf("failed to initialize config: %w", err))
	}

	println("Hello from control plane")
}
