package guestinit

import (
	"beanstack/internal/guestinit/logging"
	"beanstack/internal/guestinit/sshd"

	"github.com/The127/go-clock"
	"github.com/The127/go-random"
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

	clk := clock.NewSystemClock()
	rnd := random.NewCryptoRandom()

	switch command {
	case "":
		stageOne(base)

	case stageTwoArg:
		stageTwo(base, clk)

	case dhcpArg:
		runDhcp(base, clk, args[2:])

	case sshdArg:
		sshd.Run(base, rnd)

	default:
		base.Errorf("unknown argument %q, holding", command)
		reapForever()
	}
}
