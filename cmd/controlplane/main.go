package main

import "beanstack/internal/controlplane/args"

func main() {
	args.Parse()

	println("Hello from control plane")
}
