package ra

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"time"

	"github.com/mdlayher/ndp"
	"go.uber.org/zap"
)

const (
	routerLifetime      = 30 * time.Minute
	prefixValidLifetime = 30 * time.Minute
	advertiseInterval   = 200 * time.Second
	currentHopLimit     = 64
	readTimeout         = time.Second
)

var (
	allNodes   = netip.MustParseAddr("ff02::1")
	allRouters = netip.MustParseAddr("ff02::2")
)

func Run(ctx context.Context, logger *zap.SugaredLogger, device string, prefix netip.Prefix) error {
	iface, err := net.InterfaceByName(device)
	if err != nil {
		return fmt.Errorf("looking up %s: %w", device, err)
	}

	conn, _, err := ndp.Listen(iface, ndp.LinkLocal)
	if err != nil {
		return fmt.Errorf("opening ndp socket on %s: %w", device, err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	err = conn.JoinGroup(allRouters)
	if err != nil {
		return fmt.Errorf("joining all routers group on %s: %w", device, err)
	}

	message := advertisement(prefix, iface.HardwareAddr)

	logger.Infof("advertising %s on %s every %s", prefix, device, advertiseInterval)

	go advertise(ctx, logger, conn, message, device)

	answerSolicitations(ctx, logger, conn, message, device)

	return nil
}

func advertisement(prefix netip.Prefix, mac net.HardwareAddr) *ndp.RouterAdvertisement {
	return &ndp.RouterAdvertisement{
		CurrentHopLimit:      currentHopLimit,
		ManagedConfiguration: true,
		OtherConfiguration:   true,
		RouterLifetime:       routerLifetime,
		Options: []ndp.Option{
			&ndp.PrefixInformation{
				PrefixLength:                   uint8(prefix.Bits()),
				OnLink:                         true,
				AutonomousAddressConfiguration: false,
				ValidLifetime:                  prefixValidLifetime,
				PreferredLifetime:              prefixValidLifetime,
				Prefix:                         prefix.Addr(),
			},
			&ndp.LinkLayerAddress{
				Direction: ndp.Source,
				Addr:      mac,
			},
		},
	}
}

func advertise(ctx context.Context, logger *zap.SugaredLogger, conn *ndp.Conn, message *ndp.RouterAdvertisement, device string) {
	ticker := time.NewTicker(advertiseInterval)
	defer ticker.Stop()

	for {
		err := conn.WriteTo(message, nil, allNodes)
		if err != nil {
			logger.Errorf("advertising on %s: %s", device, err)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func answerSolicitations(ctx context.Context, logger *zap.SugaredLogger, conn *ndp.Conn, message *ndp.RouterAdvertisement, device string) {
	for {
		if ctx.Err() != nil {
			return
		}

		err := conn.SetReadDeadline(time.Now().Add(readTimeout))
		if err != nil {
			return
		}

		received, _, from, err := conn.ReadFrom()
		if err != nil {
			continue
		}

		_, ok := received.(*ndp.RouterSolicitation)
		if !ok {
			continue
		}

		err = conn.WriteTo(message, nil, allNodes)
		if err != nil {
			logger.Errorf("answering router solicitation from %s on %s: %s", from, device, err)
		}
	}
}
