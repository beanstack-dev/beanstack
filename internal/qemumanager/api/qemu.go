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

	volumes := make([]manager.ReconcileInstanceRequestVolume, 0, len(req.Volumes))
	for _, volume := range req.Volumes {
		volumes = append(volumes, manager.ReconcileInstanceRequestVolume{
			Serial: volume.GetSerial(),
			Pool:   volume.GetPool(),
			Name:   volume.GetName(),
		})
	}

	err := manager.Instance.ScheduleInstance(manager.ReconcileInstanceRequest{
		Id:               uuid.MustParse(req.GetId()),
		CpuCores:         req.GetSpec().GetCpuCores(),
		RamBytes:         req.GetSpec().GetRamBytes(),
		DiskBytes:        req.GetSpec().GetDiskBytes(),
		ReadonlyDisk:     req.GetReadonlyDisk(),
		ImageHash:        req.GetImageId(),
		Networks:         networks,
		Volumes:          volumes,
		State:            types.VmState(req.GetState()),
		CloudInitMeta:    req.GetCloudInit().GetMeta(),
		CloudInitNetwork: req.GetCloudInit().GetNetwork(),
		CloudInitVendor:  req.GetCloudInit().GetVendor(),
		CloudInitUser:    req.GetCloudInit().GetUser(),
	})
	if err != nil {
		return nil, fmt.Errorf("scheduling reconciliation: %w", err)
	}

	return &qemumanager.ReconcileVMResponse{}, nil
}

func (s *QemuServiceServer) StartTerminalServer(_ context.Context, req *qemumanager.StartTerminalServerRequest) (*qemumanager.StartTerminalServerResponse, error) {
	vmId := uuid.MustParse(req.GetVmId())

	err := manager.Instance.StartTerminalServer(vmId)
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	return &qemumanager.StartTerminalServerResponse{}, nil
}
