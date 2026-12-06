package advertiser

import (
	agentdhcp "beanstack/api/agent/dhcp"
	"beanstack/api/agent/dhcp/dhcpconnect"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/stamp"
	"context"
	"fmt"
	"net"
	"net/netip"
	"time"

	"connectrpc.com/connect"
	"github.com/mdlayher/ndp"
	"go.uber.org/zap"
	"golang.org/x/net/ipv6"
	"golang.org/x/sys/unix"
)

const (
	routerLifetime      = 30 * time.Minute
	prefixValidLifetime = 30 * time.Minute
	advertiseInterval   = 200 * time.Second
	currentHopLimit     = 64
	ndpHopLimit         = 255
	maxPacketSize       = 1500
)

var allNodes = net.ParseIP("ff02::1")

type Advertiser struct {
	agent           dhcpconnect.DhcpServiceClient
	conn            *ipv6.PacketConn
	interfaceIndex  int
	interfaceName   string
	baseAddress     net.IP
	metadataAddress netip.Addr
}

func Start(ctx context.Context, agent dhcpconnect.DhcpServiceClient, interfaceName string, metadataBaseAddress net.IP, metadataAddress net.IP) error {
	iface, err := net.InterfaceByName(interfaceName)
	if err != nil {
		return fmt.Errorf("looking up %s: %w", interfaceName, err)
	}

	metadata, ok := netip.AddrFromSlice(metadataAddress.To16())
	if !ok {
		return fmt.Errorf("invalid metadata address %s", metadataAddress)
	}

	listener, err := net.ListenPacket("ip6:ipv6-icmp", "::")
	if err != nil {
		return fmt.Errorf("opening icmpv6 socket: %w", err)
	}

	rawConn, err := listener.(*net.IPConn).SyscallConn()
	if err != nil {
		return fmt.Errorf("getting raw connection: %w", err)
	}

	var sockoptErr error

	err = rawConn.Control(func(fd uintptr) {
		sockoptErr = unix.SetsockoptInt(int(fd), unix.SOL_IPV6, unix.IPV6_FREEBIND, 1)
	})
	if err == nil {
		err = sockoptErr
	}

	if err != nil {
		return fmt.Errorf("enabling freebind: %w", err)
	}

	packetConn := ipv6.NewPacketConn(listener)

	filter := &ipv6.ICMPFilter{}
	filter.SetAll(true)
	filter.Accept(ipv6.ICMPTypeRouterSolicitation)

	err = packetConn.SetICMPFilter(filter)
	if err != nil {
		return fmt.Errorf("setting icmpv6 filter: %w", err)
	}

	err = packetConn.SetControlMessage(ipv6.FlagDst, true)
	if err != nil {
		return fmt.Errorf("requesting destination addresses: %w", err)
	}

	a := &Advertiser{
		agent:           agent,
		conn:            packetConn,
		interfaceIndex:  iface.Index,
		interfaceName:   interfaceName,
		baseAddress:     metadataBaseAddress.To16(),
		metadataAddress: metadata,
	}

	logging.FromContext(ctx).Infof("router advertiser answering solicitations on %s and advertising every %s", interfaceName, advertiseInterval)

	go a.answerSolicitations(ctx)
	go a.advertisePeriodically(ctx)

	return nil
}

func (a *Advertiser) answerSolicitations(ctx context.Context) {
	logger := logging.FromContext(ctx)
	buf := make([]byte, maxPacketSize)

	go func() {
		<-ctx.Done()
		logging.CloseAndLog(ctx, a.conn, "router advertisement socket")
	}()

	for {
		_, cm, from, err := a.conn.ReadFrom(buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}

			logger.Errorf("reading solicitation: %v", err)

			continue
		}

		if cm == nil || cm.Dst == nil {
			logger.Debugf("dropping solicitation from %s without a destination address", from)
			continue
		}

		mac, interfaceIndex, stamped := stamp.Decode(a.baseAddress, cm.Dst)
		if !stamped {
			logger.Debugf("dropping solicitation from %s to unstamped address %s", from, cm.Dst)
			continue
		}

		response, err := a.agent.ResolveRouter6(ctx, connect.NewRequest(&agentdhcp.ResolveRouter6Request{
			InterfaceIndex: interfaceIndex,
			MacAddress:     mac.String(),
		}))
		if err != nil {
			if connect.CodeOf(err) == connect.CodeNotFound {
				logger.Debugf("ignoring solicitation on interface %d: no router here", interfaceIndex)
				continue
			}

			logger.Errorf("resolving router for interface %d: %v", interfaceIndex, err)

			continue
		}

		err = a.advertise(response.Msg.GetRouter())
		if err != nil {
			logger.Errorf("answering solicitation on interface %d: %v", interfaceIndex, err)
		}
	}
}

func (a *Advertiser) advertisePeriodically(ctx context.Context) {
	logger := logging.FromContext(ctx)

	ticker := time.NewTicker(advertiseInterval)
	defer ticker.Stop()

	for {
		a.advertiseToAll(ctx, logger)

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *Advertiser) advertiseToAll(ctx context.Context, logger *zap.SugaredLogger) {
	response, err := a.agent.ListRouters6(ctx, connect.NewRequest(&agentdhcp.ListRouters6Request{}))
	if err != nil {
		logger.Errorf("listing routers: %v", err)
		return
	}

	for _, router := range response.Msg.GetRouters() {
		err = a.advertise(router)
		if err != nil {
			logger.Errorf("advertising on interface %d: %v", router.GetInterfaceIndex(), err)
		}
	}
}

func (a *Advertiser) advertise(router *agentdhcp.Router6) error {
	message, err := advertisement(router, a.metadataAddress)
	if err != nil {
		return err
	}

	payload, err := ndp.MarshalMessage(message)
	if err != nil {
		return fmt.Errorf("marshalling advertisement: %w", err)
	}

	mac, err := net.ParseMAC(router.GetMacAddress())
	if err != nil {
		return fmt.Errorf("parsing adapter mac %q: %w", router.GetMacAddress(), err)
	}

	cm := &ipv6.ControlMessage{
		Src:      stamp.Encode(a.baseAddress, mac, router.GetInterfaceIndex()),
		IfIndex:  a.interfaceIndex,
		HopLimit: ndpHopLimit,
	}

	_, err = a.conn.WriteTo(payload, cm, &net.IPAddr{IP: allNodes, Zone: a.interfaceName})
	if err != nil {
		return fmt.Errorf("sending advertisement: %w", err)
	}

	return nil
}

func advertisement(router *agentdhcp.Router6, metadataAddress netip.Addr) (*ndp.RouterAdvertisement, error) {
	prefix, err := netip.ParsePrefix(router.GetPrefix())
	if err != nil {
		return nil, fmt.Errorf("parsing prefix %q: %w", router.GetPrefix(), err)
	}

	routerMac, err := net.ParseMAC(router.GetRouterMacAddress())
	if err != nil {
		return nil, fmt.Errorf("parsing router mac %q: %w", router.GetRouterMacAddress(), err)
	}

	lifetime := time.Duration(0)
	if router.GetNatEnabled() {
		lifetime = routerLifetime
	}

	return &ndp.RouterAdvertisement{
		CurrentHopLimit:      currentHopLimit,
		ManagedConfiguration: true,
		OtherConfiguration:   true,
		RouterLifetime:       lifetime,
		Options: []ndp.Option{
			&ndp.PrefixInformation{
				PrefixLength:                   uint8(prefix.Bits()), //nolint:gosec // Prefix lengths are at most 128.
				OnLink:                         true,
				AutonomousAddressConfiguration: false,
				ValidLifetime:                  prefixValidLifetime,
				PreferredLifetime:              prefixValidLifetime,
				Prefix:                         prefix.Addr(),
			},
			&ndp.PrefixInformation{
				PrefixLength:                   128,
				OnLink:                         true,
				AutonomousAddressConfiguration: false,
				ValidLifetime:                  prefixValidLifetime,
				PreferredLifetime:              prefixValidLifetime,
				Prefix:                         metadataAddress,
			},
			&ndp.LinkLayerAddress{
				Direction: ndp.Source,
				Addr:      routerMac,
			},
		},
	}, nil
}
