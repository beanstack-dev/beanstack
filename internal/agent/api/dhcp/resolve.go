package dhcp

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/netdev"
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"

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
		prefixLength:  uint32(prefix.Bits()),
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
	if !prefix.Addr().Is6() {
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
		prefixLength: uint32(prefix.Bits()),
	}, nil
}
