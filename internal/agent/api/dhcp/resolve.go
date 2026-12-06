package dhcp

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/netdev"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"

	"github.com/google/uuid"
	"github.com/vishvananda/netlink"
)

type lease struct {
	address       string
	prefixLength  uint32
	router        string
	serverAddress string
	nameservers   []string
}

func leaseNameservers(network *repositories.Network) ([]string, error) {
	switch network.GetDnsMode() {
	case repositories.DnsModeDefault, repositories.DnsModeNone:
		return nil, nil

	case repositories.DnsModeCustom:
		for _, nameserver := range network.GetDnsNameservers() {
			address, err := netip.ParseAddr(nameserver)
			if err != nil {
				return nil, fmt.Errorf("parsing nameserver %q: %w", nameserver, err)
			}

			if !address.Is4() {
				return nil, fmt.Errorf("nameserver %q is not an IPv4 address", nameserver)
			}
		}

		return network.GetDnsNameservers(), nil

	default:
		return nil, fmt.Errorf("unknown dns mode: %s", network.GetDnsMode())
	}
}

func resolveAdapter(ctx context.Context, dbContext db.Context, interfaceIndex uint32, macAddress string) (*repositories.NetworkAdapter, *repositories.Network, error) {
	presented, err := net.ParseMAC(macAddress)
	if err != nil {
		return nil, nil, fmt.Errorf("parsing mac address %q: %w", macAddress, err)
	}

	iface, err := netlink.LinkByIndex(int(interfaceIndex))
	if err != nil {
		return nil, nil, fmt.Errorf("querying network interface: %w", err)
	}

	adapterKey, ok := netdev.KeyFromName(iface.Attrs().Name)
	if !ok {
		return nil, nil, fmt.Errorf("interface %q is not a beanstack instance device", iface.Attrs().Name)
	}

	adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithAdapterKey(adapterKey))
	if err != nil {
		return nil, nil, fmt.Errorf("getting network adapter: %w", err)
	}

	adapterMac, err := net.ParseMAC(adapter.GetMacAddress())
	if err != nil {
		return nil, nil, fmt.Errorf("parsing adapter mac address %q: %w", adapter.GetMacAddress(), err)
	}

	if !strings.EqualFold(presented.String(), adapterMac.String()) {
		return nil, nil, fmt.Errorf("presented mac address does not belong to this adapter")
	}

	network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkId())
	if err != nil {
		return nil, nil, fmt.Errorf("getting network: %w", err)
	}

	return adapter, network, nil
}

func resolveLease(ctx context.Context, dbContext db.Context, interfaceIndex uint32, macAddress string) (*lease, error) {
	adapter, network, err := resolveAdapter(ctx, dbContext, interfaceIndex, macAddress)
	if err != nil {
		return nil, err
	}

	if network.GetIpamMode() == repositories.IpamModeUnmanaged {
		return nil, nil
	}

	if network.GetSubnet() == "" {
		return nil, nil
	}

	addresses := adapter.GetFixedAddresses()
	if len(addresses) == 0 {
		return nil, nil
	}

	prefix, err := netip.ParsePrefix(network.GetSubnet())
	if err != nil {
		return nil, fmt.Errorf("parsing subnet %q: %w", network.GetSubnet(), err)
	}

	prefix = prefix.Masked()
	if !prefix.Addr().Is4() {
		return nil, nil
	}

	address, err := netip.ParseAddr(addresses[0])
	if err != nil {
		return nil, fmt.Errorf("parsing address %q: %w", addresses[0], err)
	}

	if !address.Is4() {
		return nil, nil
	}

	gateway := prefix.Addr().Next()

	router := ""
	if network.GetNatEnabled() {
		router = gateway.String()
	}

	nameservers, err := leaseNameservers(network)
	if err != nil {
		return nil, err
	}

	return &lease{
		address:       address.String(),
		prefixLength:  uint32(prefix.Bits()), //nolint:gosec // Prefix lengths are at most 128.
		router:        router,
		serverAddress: gateway.String(),
		nameservers:   nameservers,
	}, nil
}

type lease6 struct {
	address      string
	prefixLength uint32
}

func resolveLease6(ctx context.Context, dbContext db.Context, interfaceIndex uint32, macAddress string) (*lease6, error) {
	adapter, network, err := resolveAdapter(ctx, dbContext, interfaceIndex, macAddress)
	if err != nil {
		return nil, err
	}

	prefix, advertised, err := advertisedPrefix(network)
	if err != nil {
		return nil, err
	}

	if !advertised {
		return nil, nil
	}

	addresses := adapter.GetFixedAddresses()
	if len(addresses) == 0 {
		return nil, nil
	}

	address, err := netip.ParseAddr(addresses[0])
	if err != nil {
		return nil, fmt.Errorf("parsing address %q: %w", addresses[0], err)
	}

	if !address.Is6() {
		return nil, nil
	}

	return &lease6{
		address:      address.String(),
		prefixLength: uint32(prefix.Bits()), //nolint:gosec // Prefix lengths are at most 128.
	}, nil
}

type router6 struct {
	interfaceIndex   uint32
	macAddress       string
	prefix           string
	natEnabled       bool
	routerMacAddress string
}

func advertisedPrefix(network *repositories.Network) (netip.Prefix, bool, error) {
	if network.GetIpamMode() == repositories.IpamModeUnmanaged {
		return netip.Prefix{}, false, nil
	}

	if network.GetSubnet() == "" {
		return netip.Prefix{}, false, nil
	}

	prefix, err := netip.ParsePrefix(network.GetSubnet())
	if err != nil {
		return netip.Prefix{}, false, fmt.Errorf("parsing subnet %q: %w", network.GetSubnet(), err)
	}

	prefix = prefix.Masked()
	if !prefix.Addr().Is6() {
		return netip.Prefix{}, false, nil
	}

	return prefix, true, nil
}

func advertisesTo(adapter *repositories.NetworkAdapter, network *repositories.Network) (netip.Prefix, bool, error) {
	if adapter.GetContainerId() != nil {
		return netip.Prefix{}, false, nil
	}

	return advertisedPrefix(network)
}

func buildRouter(interfaceIndex uint32, adapter *repositories.NetworkAdapter, network *repositories.Network, prefix netip.Prefix) (*router6, error) {
	segmentId, err := network.GetSegmentId()
	if err != nil {
		return nil, err
	}

	return &router6{
		interfaceIndex:   interfaceIndex,
		macAddress:       adapter.GetMacAddress(),
		prefix:           prefix.String(),
		natEnabled:       network.GetNatEnabled(),
		routerMacAddress: netdev.GatewayMacAddress(int(segmentId)).String(),
	}, nil
}

func resolveRouter6(ctx context.Context, dbContext db.Context, interfaceIndex uint32, macAddress string) (*router6, error) {
	adapter, network, err := resolveAdapter(ctx, dbContext, interfaceIndex, macAddress)
	if err != nil {
		return nil, err
	}

	prefix, advertised, err := advertisesTo(adapter, network)
	if err != nil {
		return nil, err
	}

	if !advertised {
		return nil, nil
	}

	return buildRouter(interfaceIndex, adapter, network, prefix)
}

func listRouters6(ctx context.Context, dbContext db.Context) ([]*router6, error) {
	logger := logging.FromContext(ctx)

	adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter())
	if err != nil {
		return nil, fmt.Errorf("listing network adapters: %w", err)
	}

	networks := map[uuid.UUID]*repositories.Network{}
	routers := []*router6{}

	for _, adapter := range adapters {
		network, loaded := networks[adapter.GetNetworkId()]
		if !loaded {
			network, err = dbContext.Networks().Find(ctx, adapter.GetNetworkId())
			if err != nil {
				return nil, fmt.Errorf("getting network %s: %w", adapter.GetNetworkId(), err)
			}

			networks[adapter.GetNetworkId()] = network
		}

		prefix, advertised, err := advertisesTo(adapter, network)
		if err != nil {
			logger.Warnf("skipping adapter %s in router list: %s", adapter.GetAdapterKey(), err)
			continue
		}

		if !advertised {
			continue
		}

		iface, err := netlink.LinkByName(netdev.NicName(adapter.GetAdapterKey()))
		if err != nil {
			var notFound netlink.LinkNotFoundError
			if errors.As(err, &notFound) {
				continue
			}

			return nil, fmt.Errorf("querying interface of adapter %s: %w", adapter.GetAdapterKey(), err)
		}

		router, err := buildRouter(netdev.Ifindex(iface.Attrs().Index), adapter, network, prefix)
		if err != nil {
			logger.Warnf("skipping adapter %s in router list: %s", adapter.GetAdapterKey(), err)
			continue
		}

		routers = append(routers, router)
	}

	return routers, nil
}
