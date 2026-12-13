package northbound

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/logging"
	"context"
	"errors"
	"fmt"
	"net/netip"

	"connectrpc.com/connect"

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

func nextFreeAddress(prefix netip.Prefix, taken map[string]*repositories.IPAddress) (string, error) {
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

	return "", connect.NewError(connect.CodeResourceExhausted, fmt.Errorf("no free address left in subnet %s", prefix))
}

func validateRequestedAddress(network *repositories.Network, requested string) error {
	addr, err := netip.ParseAddr(requested)
	if err != nil {
		return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("address %q is not a valid address", requested))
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
		return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("address %s is outside the network's subnet %s", addr, prefix))
	}

	if addr == prefix.Addr() {
		return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("address %s is the network's network address", addr))
	}

	if addr == prefix.Addr().Next() {
		return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("address %s is the network's gateway", addr))
	}

	if broadcast, ok := broadcastAddress(prefix); ok && addr == broadcast {
		return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("address %s is the network's broadcast address", addr))
	}

	return nil
}

type ipAllocator struct {
	network   *repositories.Network
	dbContext db.Context

	taken map[string]*repositories.IPAddress
	free  []*repositories.IPAddress
}

func newIPAllocator(ctx context.Context, dbContext db.Context, network *repositories.Network) (*ipAllocator, error) {
	existing, err := dbContext.IPAddresses().List(ctx, repositories.NewIPAddressFilter().WithNetworkID(network.GetID()))
	if err != nil {
		return nil, fmt.Errorf("listing addresses of network %s: %w", network.GetName(), err)
	}

	allocator := &ipAllocator{
		network:   network,
		dbContext: dbContext,
		taken:     make(map[string]*repositories.IPAddress, len(existing)),
	}

	for _, address := range existing {
		allocator.taken[address.GetAddress()] = address
		if address.GetNetworkAdapterID() == nil && address.GetKind() == repositories.IPAddressKindFixed {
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

func (a *ipAllocator) insert(kind repositories.IPAddressKind, name string, address string) (*repositories.IPAddress, error) {
	var created *repositories.IPAddress

	switch kind {
	case repositories.IPAddressKindFixed:
		created = repositories.NewIPAddress(a.network.GetID(), address)

	case repositories.IPAddressKindFloating:
		networkID := a.network.GetID()
		created = repositories.NewFloatingIPAddress(name, &networkID, address)

	default:
		return nil, fmt.Errorf("unknown address kind: %s", kind)
	}

	a.dbContext.IPAddresses().Insert(created)
	a.taken[address] = created

	return created, nil
}

func (a *ipAllocator) adopt(kind repositories.IPAddressKind, name string, existing *repositories.IPAddress) (*repositories.IPAddress, error) {
	a.dropFree(existing.GetAddress())

	switch kind {
	case repositories.IPAddressKindFixed:

	case repositories.IPAddressKindFloating:
		existing.ConvertToFloating(name)
		a.dbContext.IPAddresses().Update(existing)

	default:
		return nil, fmt.Errorf("unknown address kind: %s", kind)
	}

	return existing, nil
}

func (a *ipAllocator) next(kind repositories.IPAddressKind, name string, requested string) (*repositories.IPAddress, error) {
	if requested != "" {
		err := validateRequestedAddress(a.network, requested)
		if err != nil {
			return nil, err
		}

		occupant, ok := a.taken[requested]
		if !ok {
			return a.insert(kind, name, requested)
		}

		if occupant.GetKind() == repositories.IPAddressKindFloating {
			return nil, connect.NewError(connect.CodeAlreadyExists, fmt.Errorf("address %s is already a vip on the network", requested))
		}

		if occupant.GetNetworkAdapterID() != nil {
			return nil, connect.NewError(connect.CodeAlreadyExists, fmt.Errorf("address %s is already in use on the network", requested))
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

var errManualAddressMissing = connect.NewError(connect.CodeInvalidArgument, errors.New("the network uses IPAM_MODE_MANUAL, an address must be supplied"))

func reserveVipAddress(
	ctx context.Context,
	scope *ioc.DependencyProvider,
	name string,
	network *repositories.Network,
	requested string,
) (*repositories.IPAddress, error) {
	innerScope := scope.NewScope()
	defer logging.CloseAndLog(ctx, innerScope, "dependency scope")

	dbFactory := ioc.GetDependency[db.Factory](innerScope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	var vip *repositories.IPAddress

	if network == nil {
		vip = repositories.NewFloatingIPAddress(name, nil, requested)
		dbContext.IPAddresses().Insert(vip)
	} else {
		if requested == "" && network.GetIpamMode() == repositories.IpamModeManual {
			return nil, errManualAddressMissing
		}

		allocator, err := newIPAllocator(ctx, dbContext, network)
		if err != nil {
			return nil, err
		}

		vip, err = allocator.next(repositories.IPAddressKindFloating, name, requested)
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

func reserveIPAddresses(
	ctx context.Context,
	scope *ioc.DependencyProvider,
	network *repositories.Network,
	requested []string,
) ([]*repositories.IPAddress, error) {
	if network.GetIpamMode() == repositories.IpamModeUnmanaged {
		if len(requested) > 0 {
			return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("the network uses IPAM_MODE_UNMANAGED, addresses cannot be supplied"))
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

	addresses := make([]*repositories.IPAddress, 0, count)
	for i := range count {
		var want string
		if i < len(requested) {
			want = requested[i]
		}

		if want == "" && network.GetIpamMode() == repositories.IpamModeManual {
			return nil, errManualAddressMissing
		}

		address, err := allocator.next(repositories.IPAddressKindFixed, "", want)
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
