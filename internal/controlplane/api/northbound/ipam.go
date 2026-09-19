package northbound

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/utils"
	"context"
	"errors"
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

func nextFreeAddress(prefix netip.Prefix, taken map[string]*repositories.IpAddress) (string, error) {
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

	return "", fmt.Errorf("no free address left in subnet %s", prefix)
}

func validateRequestedAddress(network *repositories.Network, requested string) error {
	addr, err := netip.ParseAddr(requested)
	if err != nil {
		return fmt.Errorf("parsing address %q: %w", requested, err)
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
		return fmt.Errorf("address %s is outside subnet %s of network %s", addr, prefix, network.GetName())
	}

	if addr == prefix.Addr() {
		return fmt.Errorf("address %s is the network address of network %s", addr, network.GetName())
	}

	if addr == prefix.Addr().Next() {
		return fmt.Errorf("address %s is the gateway of network %s", addr, network.GetName())
	}

	if broadcast, ok := broadcastAddress(prefix); ok && addr == broadcast {
		return fmt.Errorf("address %s is the broadcast address of network %s", addr, network.GetName())
	}

	return nil
}

type ipAllocator struct {
	network   *repositories.Network
	dbContext db.Context

	taken map[string]*repositories.IpAddress
	free  []*repositories.IpAddress
}

func newIpAllocator(ctx context.Context, dbContext db.Context, network *repositories.Network) (*ipAllocator, error) {
	existing, err := dbContext.IpAddresses().List(ctx, repositories.NewIpAddressFilter().WithNetworkId(network.GetId()))
	if err != nil {
		return nil, fmt.Errorf("listing addresses of network %s: %w", network.GetName(), err)
	}

	allocator := &ipAllocator{
		network:   network,
		dbContext: dbContext,
		taken:     make(map[string]*repositories.IpAddress, len(existing)),
	}

	for _, address := range existing {
		allocator.taken[address.GetAddress()] = address
		if address.GetNetworkAdapterId() == nil && address.GetKind() == repositories.IpAddressKindFixed {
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

func (a *ipAllocator) insert(kind repositories.IpAddressKind, name string, address string) (*repositories.IpAddress, error) {
	var created *repositories.IpAddress

	switch kind {
	case repositories.IpAddressKindFixed:
		created = repositories.NewIpAddress(a.network.GetId(), address)

	case repositories.IpAddressKindFloating:
		networkId := a.network.GetId()
		created = repositories.NewFloatingIpAddress(name, &networkId, address)

	default:
		return nil, fmt.Errorf("unknown address kind: %s", kind)
	}

	a.dbContext.IpAddresses().Insert(created)
	a.taken[address] = created
	return created, nil
}

func (a *ipAllocator) adopt(kind repositories.IpAddressKind, name string, existing *repositories.IpAddress) (*repositories.IpAddress, error) {
	a.dropFree(existing.GetAddress())

	switch kind {
	case repositories.IpAddressKindFixed:

	case repositories.IpAddressKindFloating:
		existing.ConvertToFloating(name)
		a.dbContext.IpAddresses().Update(existing)

	default:
		return nil, fmt.Errorf("unknown address kind: %s", kind)
	}

	return existing, nil
}

func (a *ipAllocator) next(kind repositories.IpAddressKind, name string, requested string) (*repositories.IpAddress, error) {
	if requested != "" {
		err := validateRequestedAddress(a.network, requested)
		if err != nil {
			return nil, err
		}

		occupant, ok := a.taken[requested]
		if !ok {
			return a.insert(kind, name, requested)
		}

		if occupant.GetKind() == repositories.IpAddressKindFloating {
			return nil, fmt.Errorf("%w: address %s is already a vip on network %s", ErrAddressTaken, requested, a.network.GetName())
		}

		if occupant.GetNetworkAdapterId() != nil {
			return nil, fmt.Errorf("%w: address %s is already in use on network %s", ErrAddressTaken, requested, a.network.GetName())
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

var ErrAddressTaken = errors.New("address taken")

var ErrAddressContended = errors.New("address contended")

const addressUniqueConstraint = "uq_ip_addresses_network_id_address"

func classifyReserveError(network *repositories.Network, err error) error {
	var saveChangesError db.SaveChangesError
	if !errors.As(err, &saveChangesError) {
		return err
	}

	violation := saveChangesError.Violation
	if violation.Kind != db.ConstraintUnique || violation.Name != addressUniqueConstraint {
		return err
	}

	return fmt.Errorf("%w: another request took the address picked on network %s at the same moment, nothing was saved", ErrAddressContended, network.GetName())
}

func reserveVipAddress(
	ctx context.Context,
	scope *ioc.DependencyProvider,
	name string,
	network *repositories.Network,
	requested string,
) (*repositories.IpAddress, error) {
	innerScope := scope.NewScope()
	defer utils.IgnoreError(innerScope.Close)

	dbFactory := ioc.GetDependency[db.Factory](innerScope)
	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	var vip *repositories.IpAddress

	if network == nil {
		vip = repositories.NewFloatingIpAddress(name, nil, requested)
		dbContext.IpAddresses().Insert(vip)
	} else {
		allocator, err := newIpAllocator(ctx, dbContext, network)
		if err != nil {
			return nil, err
		}

		vip, err = allocator.next(repositories.IpAddressKindFloating, name, requested)
		if err != nil {
			return nil, err
		}
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil && network != nil {
		return nil, classifyReserveError(network, fmt.Errorf("saving changes: %w", err))
	}
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return vip, nil
}

func reserveIpAddresses(
	ctx context.Context,
	scope *ioc.DependencyProvider,
	network *repositories.Network,
	requested []string,
) ([]*repositories.IpAddress, error) {
	if network.GetIpamMode() == repositories.IpamModeUnmanaged {
		if len(requested) > 0 {
			return nil, fmt.Errorf("network %s uses unmanaged ipam, addresses cannot be supplied", network.GetName())
		}

		return nil, nil
	}

	count := len(requested)
	if network.GetIpamMode() == repositories.IpamModeAuto {
		count = max(count, 1)
	}

	if count == 0 {
		return nil, nil
	}

	innerScope := scope.NewScope()
	defer utils.IgnoreError(innerScope.Close)

	dbFactory := ioc.GetDependency[db.Factory](innerScope)
	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	allocator, err := newIpAllocator(ctx, dbContext, network)
	if err != nil {
		return nil, err
	}

	addresses := make([]*repositories.IpAddress, 0, count)
	for i := range count {
		var want string
		if i < len(requested) {
			want = requested[i]
		}

		if want == "" && network.GetIpamMode() == repositories.IpamModeManual {
			return nil, fmt.Errorf("network %s uses manual ipam, an address must be supplied", network.GetName())
		}

		address, err := allocator.next(repositories.IpAddressKindFixed, "", want)
		if err != nil {
			return nil, err
		}

		addresses = append(addresses, address)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, classifyReserveError(network, fmt.Errorf("saving changes: %w", err))
	}

	return addresses, nil
}
