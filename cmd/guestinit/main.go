package main

import (
	"beanstack/internal/guestinit"
	"beanstack/internal/guestinit/logging"
	"beanstack/internal/guestinit/sshd"
	"os"
)

func main() {
	base := logging.New(os.Stdout)

	if len(os.Args) > 1 && os.Args[1] == guestinit.StageTwoArg {
		guestinit.StageTwo(base)
		return
	}

	if len(os.Args) > 1 && os.Args[1] == guestinit.DhcpArg {
		guestinit.RunDhcp(base, os.Args[2:])
		return
	}

	if len(os.Args) > 1 && os.Args[1] == guestinit.SshdArg {
		sshd.Run(base)
		return
	}

	guestinit.StageOne(base)
}
