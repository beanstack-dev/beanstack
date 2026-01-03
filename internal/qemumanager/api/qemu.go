package api

import (
	"beanstack/api/qemumanager"
	"beanstack/internal/qemumanager/manager"
	"beanstack/internal/shared/types"
	"context"
	"encoding/base64"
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

	var cloudInitVendor, cloudInitMeta, cloudInitUser, cloudInitNetwork string
	if req.GetCloudInit().GetVendor() != "" {
		decoded, err := base64.RawStdEncoding.DecodeString(req.GetCloudInit().GetVendor())
		if err != nil {
			return nil, fmt.Errorf("invalid base64 in cloud_init.vendor: %w", err)
		}
		cloudInitVendor = string(decoded)
	}

	if req.GetCloudInit().GetMeta() != "" {
		decoded, err := base64.RawStdEncoding.DecodeString(req.GetCloudInit().GetMeta())
		if err != nil {
			return nil, fmt.Errorf("invalid base64 in cloud_init.meta: %w", err)
		}
		cloudInitMeta = string(decoded)
	}

	if req.GetCloudInit().GetUser() != "" {
		decoded, err := base64.RawStdEncoding.DecodeString(req.GetCloudInit().GetUser())
		if err != nil {
			return nil, fmt.Errorf("invalid base64 in cloud_init.user: %w", err)
		}
		cloudInitUser = string(decoded)
	}

	if req.GetCloudInit().GetNetwork() != "" {
		decoded, err := base64.RawStdEncoding.DecodeString(req.GetCloudInit().GetNetwork())
		if err != nil {
			return nil, fmt.Errorf("invalid base64 in cloud_init.network: %w", err)
		}
		cloudInitNetwork = string(decoded)
	}

	err := manager.Instance.ScheduleInstance(manager.ReconcileInstanceRequest{
		Id:               uuid.MustParse(req.GetId()),
		CpuCores:         req.GetSpec().GetCpuCores(),
		RamBytes:         req.GetSpec().GetRamBytes(),
		DiskBytes:        req.GetSpec().GetDiskBytes(),
		ImageHash:        req.GetImageId(),
		Networks:         networks,
		State:            types.InstanceState(req.GetState()),
		CloudInitVendor:  cloudInitVendor,
		CloudInitMeta:    cloudInitMeta,
		CloudInitUser:    cloudInitUser,
		CloudInitNetwork: cloudInitNetwork,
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
