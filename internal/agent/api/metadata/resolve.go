package metadata

import (
	"beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/netdev"
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/vishvananda/netlink"
)

type resolvedInstance struct {
	id           uuid.UUID
	serialNumber string
	cloudInit    *types.CloudInitData
}

func resolveInstance(ctx context.Context, dbContext db.Context, interfaceIndex uint32) (*resolvedInstance, error) {
	iface, err := netlink.LinkByIndex(int(interfaceIndex))
	if err != nil {
		return nil, fmt.Errorf("querying network interface: %w", err)
	}

	adapterKey, ok := netdev.KeyFromName(iface.Attrs().Name)
	if !ok {
		return nil, fmt.Errorf("interface %q is not a beanstack instance device", iface.Attrs().Name)
	}

	networkAdapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithAdapterKey(adapterKey))
	if err != nil {
		return nil, fmt.Errorf("getting network adapter: %w", err)
	}

	switch {
	case networkAdapter.GetVMID() != nil:
		vm, err := dbContext.Vms().First(ctx, repositories.NewVMFilter().WithID(*networkAdapter.GetVMID()))
		if err != nil {
			return nil, fmt.Errorf("getting vm: %w", err)
		}

		return &resolvedInstance{
			id:           vm.GetID(),
			serialNumber: vm.GetSerialNumber(),
			cloudInit: &types.CloudInitData{
				Meta:    vm.GetCloudInitMetaData(),
				Vendor:  vm.GetCloudInitVendorData(),
				User:    vm.GetCloudInitUserData(),
				Network: vm.GetCloudInitNetworkConfig(),
			},
		}, nil

	case networkAdapter.GetMicroVMID() != nil:
		microVM, err := dbContext.MicroVms().First(ctx, repositories.NewMicroVMFilter().WithID(*networkAdapter.GetMicroVMID()))
		if err != nil {
			return nil, fmt.Errorf("getting microvm: %w", err)
		}

		return &resolvedInstance{
			id:           microVM.GetID(),
			serialNumber: microVM.GetSerialNumber(),
			cloudInit: &types.CloudInitData{
				Meta:    microVM.GetCloudInitMetaData(),
				Vendor:  microVM.GetCloudInitVendorData(),
				User:    microVM.GetCloudInitUserData(),
				Network: microVM.GetCloudInitNetworkConfig(),
			},
		}, nil

	case networkAdapter.GetContainerID() != nil:
		container, err := dbContext.Containers().First(ctx, repositories.NewContainerFilter().WithID(*networkAdapter.GetContainerID()))
		if err != nil {
			return nil, fmt.Errorf("getting container: %w", err)
		}

		return &resolvedInstance{id: container.GetID(), serialNumber: container.GetSerialNumber()}, nil

	default:
		return nil, fmt.Errorf("network adapter is owned by no instance")
	}
}
