package api

import (
	"beanstack/api/qemumanager"
	"beanstack/internal/qemumanager/manager"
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
	networks := make([]manager.ReconcileInstanceRequestNetwork, 0, len(req.GetNetworks()))
	for _, network := range req.GetNetworks() {
		mac, err := net.ParseMAC(network.GetMacAddress())
		if err != nil {
			return nil, fmt.Errorf("parsing mac address: %w", err)
		}

		networks = append(networks, manager.ReconcileInstanceRequestNetwork{
			AdapterName: network.GetAdapterName(),
			MacAddress:  mac,
			BridgeName:  network.GetBridgeName(),
		})
	}

	err := manager.Instance.ScheduleInstance(manager.ReconcileInstanceRequest{
		Id:               uuid.MustParse(req.GetId()),
		CpuCores:         req.GetSpec().GetCpuCores(),
		RamBytes:         req.GetSpec().GetRamBytes(),
		DiskBytes:        req.GetSpec().GetDiskBytes(),
		ImageHash:        req.GetImageId(),
		Networks:         networks,
		State:            types.InstanceState(req.GetState()),
		CloudInitMeta:    req.GetCloudInit().GetMeta(),
		CloudInitNetwork: req.GetCloudInit().GetNetwork(),
		CloudInitVendor:  req.GetCloudInit().GetVendor(),
		CloudInitUser:    req.GetCloudInit().GetUser(),
	})
	if err != nil {
		return nil, err
	}

	return &qemumanager.ReconcileVMResponse{}, nil
}

func (s *QemuServiceServer) StartTerminalServer(_ context.Context, req *qemumanager.StartTerminalServerRequest) (*qemumanager.StartTerminalServerResponse, error) {
	id := uuid.MustParse(req.GetInstanceId())

	err := manager.Instance.StartTerminalServer(id)
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	return &qemumanager.StartTerminalServerResponse{}, nil
}
