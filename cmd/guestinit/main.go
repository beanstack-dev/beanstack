package main

import (
	"beanstack/internal/guestinit"
	"beanstack/internal/guestinit/logging"
	"os"
)

func main() {
	guestinit.Run(logging.New(os.Stdout), os.Args)
}
