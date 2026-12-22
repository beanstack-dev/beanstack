package queries

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/models"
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

type Lease struct {
	Address       string
	PrefixLength  uint32
	Router        string
	ServerAddress string
	Nameservers   []string
}

func leaseNameservers(network *models.Network) ([]string, error) {
	switch network.GetDNSMode() {
	case models.DNSModeDefault, models.DNSModeNone:
		return nil, nil

	case models.DNSModeCustom:
		for _, nameserver := range network.GetDNSNameservers() {
			address, err := netip.ParseAddr(nameserver)
			if err != nil {
				return nil, fmt.Errorf("parsing nameserver %q: %w", nameserver, err)
			}

			if !address.Is4() {
				return nil, fmt.Errorf("nameserver %q is not an IPv4 address", nameserver)
			}
		}

		return network.GetDNSNameservers(), nil

	default:
		return nil, fmt.Errorf("unknown dns mode: %s", network.GetDNSMode())
	}
}

func resolveAdapterOfInterface(ctx context.Context, dbContext db.Context, interfaceIndex uint32, macAddress string) (*models.NetworkAdapter, *models.Network, error) {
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

	network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkID())
	if err != nil {
		return nil, nil, fmt.Errorf("getting network: %w", err)
	}

	return adapter, network, nil
}

func resolveLease(ctx context.Context, dbContext db.Context, interfaceIndex uint32, macAddress string) (*Lease, error) {
	adapter, network, err := resolveAdapterOfInterface(ctx, dbContext, interfaceIndex, macAddress)
	if err != nil {
		return nil, err
	}

	return leaseOf(adapter, network)
}

func leaseOf(adapter *models.NetworkAdapter, network *models.Network) (*Lease, error) {
	if network.GetIpamMode() == models.IpamModeUnmanaged {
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

	return &Lease{
		Address:       address.String(),
		PrefixLength:  uint32(prefix.Bits()), //nolint:gosec // Prefix lengths are at most 128.
		Router:        router,
		ServerAddress: gateway.String(),
		Nameservers:   nameservers,
	}, nil
}

type Lease6 struct {
	Address      string
	PrefixLength uint32
}

func resolveLease6(ctx context.Context, dbContext db.Context, interfaceIndex uint32, macAddress string) (*Lease6, error) {
	adapter, network, err := resolveAdapterOfInterface(ctx, dbContext, interfaceIndex, macAddress)
	if err != nil {
		return nil, err
	}

	return lease6Of(adapter, network)
}

func lease6Of(adapter *models.NetworkAdapter, network *models.Network) (*Lease6, error) {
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

	return &Lease6{
		Address:      address.String(),
		PrefixLength: uint32(prefix.Bits()), //nolint:gosec // Prefix lengths are at most 128.
	}, nil
}

type Router6 struct {
	InterfaceIndex   uint32
	MACAddress       string
	Prefix           string
	NATEnabled       bool
	RouterMACAddress string
}

func advertisedPrefix(network *models.Network) (netip.Prefix, bool, error) {
	if network.GetIpamMode() == models.IpamModeUnmanaged {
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

func advertisesTo(adapter *models.NetworkAdapter, network *models.Network) (netip.Prefix, bool, error) {
	if adapter.GetContainerID() != nil {
		return netip.Prefix{}, false, nil
	}

	return advertisedPrefix(network)
}

func buildRouter(interfaceIndex uint32, adapter *models.NetworkAdapter, network *models.Network, prefix netip.Prefix) (*Router6, error) {
	segmentID, err := network.GetSegmentID()
	if err != nil {
		return nil, err
	}

	return &Router6{
		InterfaceIndex:   interfaceIndex,
		MACAddress:       adapter.GetMacAddress(),
		Prefix:           prefix.String(),
		NATEnabled:       network.GetNatEnabled(),
		RouterMACAddress: netdev.GatewayMacAddress(int(segmentID)).String(),
	}, nil
}

func resolveRouter6(ctx context.Context, dbContext db.Context, interfaceIndex uint32, macAddress string) (*Router6, error) {
	adapter, network, err := resolveAdapterOfInterface(ctx, dbContext, interfaceIndex, macAddress)
	if err != nil {
		return nil, err
	}

	return routerOf(interfaceIndex, adapter, network)
}

func routerOf(interfaceIndex uint32, adapter *models.NetworkAdapter, network *models.Network) (*Router6, error) {
	prefix, advertised, err := advertisesTo(adapter, network)
	if err != nil {
		return nil, err
	}

	if !advertised {
		return nil, nil
	}

	return buildRouter(interfaceIndex, adapter, network, prefix)
}

func listRouters6(ctx context.Context, dbContext db.Context) ([]*Router6, error) {
	logger := logging.FromContext(ctx)

	adapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter())
	if err != nil {
		return nil, fmt.Errorf("listing network adapters: %w", err)
	}

	networks := map[uuid.UUID]*models.Network{}
	routers := []*Router6{}

	for _, adapter := range adapters {
		network, loaded := networks[adapter.GetNetworkID()]
		if !loaded {
			network, err = dbContext.Networks().Find(ctx, adapter.GetNetworkID())
			if err != nil {
				return nil, fmt.Errorf("getting network %s: %w", adapter.GetNetworkID(), err)
			}

			networks[adapter.GetNetworkID()] = network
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

type ResolveLeaseQuery struct {
	InterfaceIndex uint32
	MACAddress     string
}

type ResolveLeaseResult struct {
	Lease *Lease
}

type ResolveLeaseHandler struct {
	dbFactory db.Factory
}

func NewResolveLeaseHandler(dbFactory db.Factory) *ResolveLeaseHandler {
	return &ResolveLeaseHandler{
		dbFactory: dbFactory,
	}
}

func (h *ResolveLeaseHandler) Handle(ctx context.Context, query ResolveLeaseQuery) (ResolveLeaseResult, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return ResolveLeaseResult{}, fmt.Errorf("creating db context: %w", err)
	}

	lease, err := resolveLease(ctx, dbContext, query.InterfaceIndex, query.MACAddress)
	if err != nil {
		return ResolveLeaseResult{}, err
	}

	return ResolveLeaseResult{Lease: lease}, nil
}

type ResolveLease6Query struct {
	InterfaceIndex uint32
	MACAddress     string
}

type ResolveLease6Result struct {
	Lease *Lease6
}

type ResolveLease6Handler struct {
	dbFactory db.Factory
}

func NewResolveLease6Handler(dbFactory db.Factory) *ResolveLease6Handler {
	return &ResolveLease6Handler{
		dbFactory: dbFactory,
	}
}

func (h *ResolveLease6Handler) Handle(ctx context.Context, query ResolveLease6Query) (ResolveLease6Result, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return ResolveLease6Result{}, fmt.Errorf("creating db context: %w", err)
	}

	lease, err := resolveLease6(ctx, dbContext, query.InterfaceIndex, query.MACAddress)
	if err != nil {
		return ResolveLease6Result{}, err
	}

	return ResolveLease6Result{Lease: lease}, nil
}

type ResolveRouter6Query struct {
	InterfaceIndex uint32
	MACAddress     string
}

type ResolveRouter6Result struct {
	Router *Router6
}

type ResolveRouter6Handler struct {
	dbFactory db.Factory
}

func NewResolveRouter6Handler(dbFactory db.Factory) *ResolveRouter6Handler {
	return &ResolveRouter6Handler{
		dbFactory: dbFactory,
	}
}

func (h *ResolveRouter6Handler) Handle(ctx context.Context, query ResolveRouter6Query) (ResolveRouter6Result, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return ResolveRouter6Result{}, fmt.Errorf("creating db context: %w", err)
	}

	router, err := resolveRouter6(ctx, dbContext, query.InterfaceIndex, query.MACAddress)
	if err != nil {
		return ResolveRouter6Result{}, err
	}

	return ResolveRouter6Result{Router: router}, nil
}

type ListRouters6Query struct{}

type ListRouters6Result struct {
	Routers []*Router6
}

type ListRouters6Handler struct {
	dbFactory db.Factory
}

func NewListRouters6Handler(dbFactory db.Factory) *ListRouters6Handler {
	return &ListRouters6Handler{
		dbFactory: dbFactory,
	}
}

func (h *ListRouters6Handler) Handle(ctx context.Context, _ ListRouters6Query) (ListRouters6Result, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return ListRouters6Result{}, fmt.Errorf("creating db context: %w", err)
	}

	routers, err := listRouters6(ctx, dbContext)
	if err != nil {
		return ListRouters6Result{}, err
	}

	return ListRouters6Result{Routers: routers}, nil
}
