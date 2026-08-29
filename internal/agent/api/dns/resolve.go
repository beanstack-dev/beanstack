package dns

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/netdev"
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/vishvananda/netlink"
)

func resolveRequestingInstance(ctx context.Context, dbContext db.Context, interfaceIndex uint32) (*uuid.UUID, error) {
	iface, err := netlink.LinkByIndex(int(interfaceIndex))
	if err != nil {
		return nil, fmt.Errorf("querying network interface: %w", err)
	}

	adapterKey, ok := netdev.KeyFromName(iface.Attrs().Name)
	if !ok {
		return nil, fmt.Errorf("interface %q is not a beanstack instance device", iface.Attrs().Name)
	}

	adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithAdapterKey(adapterKey))
	if err != nil {
		return nil, fmt.Errorf("getting network adapter: %w", err)
	}

	switch {
	case adapter.GetVmId() != nil:
		return adapter.GetVmId(), nil

	case adapter.GetMicroVmId() != nil:
		return adapter.GetMicroVmId(), nil

	case adapter.GetContainerId() != nil:
		return adapter.GetContainerId(), nil

	default:
		return nil, fmt.Errorf("adapter %s belongs to no instance", adapter.GetAdapterKey())
	}
}
