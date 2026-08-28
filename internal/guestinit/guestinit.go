package guestinit

import (
	"beanstack/internal/guestinit/logging"
	"beanstack/internal/guestinit/sshd"
)

const (
	stageTwoArg = "--stage2"
	dhcpArg     = "--dhcp"
	sshdArg     = "--sshd"

	newRoot      = "/rootfs"
	beanstackDir = ".beanstack"
	initPath     = "/" + beanstackDir + "/init"

	rootDevice = "/dev/vda"
)

func Run(base *logging.Logger, args []string) {
	command := ""
	if len(args) > 1 {
		command = args[1]
	}

	switch command {
	case "":
		stageOne(base)

	case stageTwoArg:
		stageTwo(base)

	case dhcpArg:
		runDhcp(base, args[2:])

	case sshdArg:
		sshd.Run(base)

	default:
		base.Errorf("unknown argument %q, holding", command)
		reapForever()
	}
}
