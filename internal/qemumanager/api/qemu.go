package api

import (
	"beanstack/api/qemumanager"
	"beanstack/internal/qemumanager/reconciler"
	"beanstack/internal/shared/types"
	"context"
	"fmt"
	"net"

	"github.com/google/uuid"
)

type QemuServiceServer struct {
	qemumanager.UnimplementedQemuServiceServer
}

func NewQemuServiceServer() *QemuServiceServer {
	return &QemuServiceServer{}
}

func (s *QemuServiceServer) ReconcileVM(_ context.Context, req *qemumanager.ReconcileVMRequest) (*qemumanager.ReconcileVMResponse, error) {
	networks := make([]reconciler.ReconcileInstanceRequestNetwork, 0, len(req.GetNetworks()))
	for _, network := range req.GetNetworks() {
		mac, err := net.ParseMAC(network.GetMacAddress())
		if err != nil {
			return nil, fmt.Errorf("parsing mac address: %w", err)
		}

		networks = append(networks, reconciler.ReconcileInstanceRequestNetwork{
			AdapterName:      network.GetAdapterName(),
			MacAddress:       mac,
			Vni:              int(network.GetVni()),
			BridgeName:       network.GetBridgeName(),
			VxlanAdapterName: network.GetVxlanAdapterName(),
		})
	}

	err := reconciler.Instance.ScheduleInstance(reconciler.ReconcileInstanceRequest{
		Id:        uuid.MustParse(req.GetId()),
		CpuCores:  req.GetSpec().GetCpuCores(),
		RamBytes:  req.GetSpec().GetRamBytes(),
		DiskBytes: req.GetSpec().GetDiskBytes(),
		ImageHash: req.GetImageId(),
		Networks:  networks,
		State:     types.InstanceState(req.GetState()),
	})
	if err != nil {
		return nil, err
	}

	return &qemumanager.ReconcileVMResponse{}, nil
}
