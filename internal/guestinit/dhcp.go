package guestinit

import (
	"beanstack/internal/dhcpclient"
	"beanstack/internal/guestinit/logging"
	"context"
	"os"
	"time"
)

const dhcpRequestTimeout = 10 * time.Second

func runDhcp(base *logging.Logger, interfaces []string) {
	log := base.Scoped("dhcp")

	if len(interfaces) == 0 {
		log.Errorf("no interfaces given")
		os.Exit(1)
	}

	err := dhcpclient.Run(context.Background(), log, interfaces, dhcpRequestTimeout)
	if err != nil {
		log.Errorf("%v", err)
		os.Exit(1)
	}
}
