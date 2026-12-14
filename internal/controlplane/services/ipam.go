package services

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"net/netip"

	"github.com/The127/ioc"
)

func broadcastAddress(prefix netip.Prefix) (netip.Addr, bool) {
	if !prefix.Addr().Is4() {
		return netip.Addr{}, false
	}

	octets := prefix.Addr().As4()
	for i := prefix.Bits(); i < 32; i++ {
		octets[i/8] |= 1 << (7 - i%8)
	}

	return netip.AddrFrom4(octets), true
}

func nextFreeAddress(prefix netip.Prefix, taken map[string]*models.IPAddress) (string, error) {
	broadcast, hasBroadcast := broadcastAddress(prefix)

	candidate := prefix.Addr().Next().Next()
	for prefix.Contains(candidate) {
		if hasBroadcast && candidate == broadcast {
			break
		}

		if _, ok := taken[candidate.String()]; !ok {
			return candidate.String(), nil
		}

		candidate = candidate.Next()
	}

	return "", fmt.Errorf("subnet %s: %w", prefix, models.ErrSubnetExhausted)
}

func validateRequestedAddress(network *models.Network, requested string) error {
	addr, err := netip.ParseAddr(requested)
	if err != nil {
		return fmt.Errorf("address %q: %w", requested, models.ErrAddressInvalid)
	}

	if network.GetSubnet() == "" {
		return nil
	}

	prefix, err := netip.ParsePrefix(network.GetSubnet())
	if err != nil {
		return fmt.Errorf("parsing subnet %q: %w", network.GetSubnet(), err)
	}

	prefix = prefix.Masked()
	if !prefix.Contains(addr) {
		return fmt.Errorf("address %s, subnet %s: %w", addr, prefix, models.ErrAddressOutsideSubnet)
	}

	if addr == prefix.Addr() {
		return fmt.Errorf("address %s: %w", addr, models.ErrAddressIsNetworkAddress)
	}

	if addr == prefix.Addr().Next() {
		return fmt.Errorf("address %s: %w", addr, models.ErrAddressIsGateway)
	}

	if broadcast, ok := broadcastAddress(prefix); ok && addr == broadcast {
		return fmt.Errorf("address %s: %w", addr, models.ErrAddressIsBroadcast)
	}

	return nil
}

type ipAllocator struct {
	network   *models.Network
	dbContext db.Context

	taken map[string]*models.IPAddress
	free  []*models.IPAddress
}

func newIPAllocator(ctx context.Context, dbContext db.Context, network *models.Network) (*ipAllocator, error) {
	existing, err := dbContext.IPAddresses().List(ctx, repositories.NewIPAddressFilter().WithNetworkID(network.GetID()))
	if err != nil {
		return nil, fmt.Errorf("listing addresses of network %s: %w", network.GetName(), err)
	}

	allocator := &ipAllocator{
		network:   network,
		dbContext: dbContext,
		taken:     make(map[string]*models.IPAddress, len(existing)),
	}

	for _, address := range existing {
		allocator.taken[address.GetAddress()] = address
		if address.GetNetworkAdapterID() == nil && address.GetKind() == models.IPAddressKindFixed {
			allocator.free = append(allocator.free, address)
		}
	}

	return allocator, nil
}

func (a *ipAllocator) dropFree(address string) {
	for i, candidate := range a.free {
		if candidate.GetAddress() == address {
			a.free = append(a.free[:i], a.free[i+1:]...)
			return
		}
	}
}

func (a *ipAllocator) insert(kind models.IPAddressKind, name string, address string) (*models.IPAddress, error) {
	var created *models.IPAddress

	switch kind {
	case models.IPAddressKindFixed:
		created = models.NewIPAddress(a.network.GetID(), address)

	case models.IPAddressKindFloating:
		networkID := a.network.GetID()
		created = models.NewFloatingIPAddress(name, &networkID, address)

	default:
		return nil, fmt.Errorf("unknown address kind: %s", kind)
	}

	a.dbContext.IPAddresses().Insert(created)
	a.taken[address] = created

	return created, nil
}

func (a *ipAllocator) adopt(kind models.IPAddressKind, name string, existing *models.IPAddress) (*models.IPAddress, error) {
	a.dropFree(existing.GetAddress())

	switch kind {
	case models.IPAddressKindFixed:

	case models.IPAddressKindFloating:
		existing.ConvertToFloating(name)
		a.dbContext.IPAddresses().Update(existing)

	default:
		return nil, fmt.Errorf("unknown address kind: %s", kind)
	}

	return existing, nil
}

func (a *ipAllocator) next(kind models.IPAddressKind, name string, requested string) (*models.IPAddress, error) {
	if requested != "" {
		err := validateRequestedAddress(a.network, requested)
		if err != nil {
			return nil, err
		}

		occupant, ok := a.taken[requested]
		if !ok {
			return a.insert(kind, name, requested)
		}

		if occupant.GetKind() == models.IPAddressKindFloating {
			return nil, fmt.Errorf("address %s: %w", requested, models.ErrAddressIsVip)
		}

		if occupant.GetNetworkAdapterID() != nil {
			return nil, fmt.Errorf("address %s: %w", requested, models.ErrAddressInUse)
		}

		return a.adopt(kind, name, occupant)
	}

	if len(a.free) > 0 {
		return a.adopt(kind, name, a.free[0])
	}

	if a.network.GetSubnet() == "" {
		return nil, fmt.Errorf("network %s has no subnet to allocate an address from, supply one", a.network.GetName())
	}

	prefix, err := netip.ParsePrefix(a.network.GetSubnet())
	if err != nil {
		return nil, fmt.Errorf("parsing subnet %q: %w", a.network.GetSubnet(), err)
	}

	address, err := nextFreeAddress(prefix.Masked(), a.taken)
	if err != nil {
		return nil, err
	}

	return a.insert(kind, name, address)
}

func ReserveVipAddress(
	ctx context.Context,
	scope *ioc.DependencyProvider,
	name string,
	network *models.Network,
	requested string,
) (*models.IPAddress, error) {
	innerScope := scope.NewScope()
	defer logging.CloseAndLog(ctx, innerScope, "dependency scope")

	dbFactory := ioc.GetDependency[db.Factory](innerScope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	var vip *models.IPAddress

	if network == nil {
		vip = models.NewFloatingIPAddress(name, nil, requested)
		dbContext.IPAddresses().Insert(vip)
	} else {
		if requested == "" && network.GetIpamMode() == models.IpamModeManual {
			return nil, models.ErrManualAddressMissing
		}

		allocator, err := newIPAllocator(ctx, dbContext, network)
		if err != nil {
			return nil, err
		}

		vip, err = allocator.next(models.IPAddressKindFloating, name, requested)
		if err != nil {
			return nil, err
		}
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return vip, nil
}

func ReserveIPAddresses(
	ctx context.Context,
	scope *ioc.DependencyProvider,
	network *models.Network,
	requested []string,
) ([]*models.IPAddress, error) {
	if network.GetIpamMode() == models.IpamModeUnmanaged {
		if len(requested) > 0 {
			return nil, models.ErrUnmanagedAddressSupplied
		}

		return nil, nil
	}

	count := len(requested)
	if network.GetIpamMode() == models.IpamModeAuto {
		count = max(count, 1)
	}

	if count == 0 {
		return nil, nil
	}

	innerScope := scope.NewScope()
	defer logging.CloseAndLog(ctx, innerScope, "dependency scope")

	dbFactory := ioc.GetDependency[db.Factory](innerScope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	allocator, err := newIPAllocator(ctx, dbContext, network)
	if err != nil {
		return nil, err
	}

	addresses := make([]*models.IPAddress, 0, count)
	for i := range count {
		var want string
		if i < len(requested) {
			want = requested[i]
		}

		if want == "" && network.GetIpamMode() == models.IpamModeManual {
			return nil, models.ErrManualAddressMissing
		}

		address, err := allocator.next(models.IPAddressKindFixed, "", want)
		if err != nil {
			return nil, err
		}

		addresses = append(addresses, address)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return addresses, nil
}
