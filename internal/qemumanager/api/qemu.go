package api

import (
	"beanstack/api/qemumanager"
	"beanstack/internal/qemumanager/manager"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"net"

	"github.com/google/uuid"
	"github.com/gwenya/qemu-driver/driver"
)

type QemuServiceServer struct {
	qemumanager.UnimplementedQemuServiceServer

	manager manager.Manager
}

func NewQemuServiceServer() *QemuServiceServer {
	return &QemuServiceServer{
		manager: manager.Instance,
	}
}

func (s *QemuServiceServer) CreateVm(ctx context.Context, req *qemumanager.CreateVmRequest) (*qemumanager.CreateVmResponse, error) {
	networks := make([]manager.NetworkOptions, 0, len(req.Networks))
	for _, network := range req.Networks {
		macAddr, err := net.ParseMAC(network.MacAddress)
		if err != nil {
			return nil, fmt.Errorf("parsing mac address %q: %w", network.MacAddress, err)
		}

		networks = append(networks, manager.NetworkOptions{
			AdapterName: network.AdapterName,
			MacAddress:  macAddr,
		})
	}

	vmId, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmId))

	err = s.manager.CreateVm(ctx, manager.CreateVmOptions{
		Id:           vmId,
		CpuCores:     req.Spec.CpuCores,
		RamBytes:     req.Spec.RamBytes,
		DiskBytes:    req.Spec.DiskBytes,
		ReadonlyDisk: req.ReadonlyDisk,
		Image:        req.Image,
		Networks:     networks,
		CloudInit: manager.CloudInitOptions{
			Vendor:  req.CloudInit.Vendor,
			Meta:    req.CloudInit.Meta,
			User:    req.CloudInit.User,
			Network: req.CloudInit.Network,
		},
		SerialNumber: req.GetSerialNumber(),
	})
	if err != nil {
		return nil, fmt.Errorf("creating vm: %w", err)
	}

	return &qemumanager.CreateVmResponse{}, nil
}

func (s *QemuServiceServer) ModifyVm(ctx context.Context, req *qemumanager.ModifyVmRequest) (*qemumanager.ModifyVmResponse, error) {
	networks := make([]manager.NetworkOptions, 0, len(req.Networks))
	for _, network := range req.Networks {
		macAddr, err := net.ParseMAC(network.MacAddress)
		if err != nil {
			return nil, fmt.Errorf("parsing mac address %q: %w", network.MacAddress, err)
		}

		networks = append(networks, manager.NetworkOptions{
			AdapterName: network.AdapterName,
			MacAddress:  macAddr,
		})
	}

	volumes := make([]manager.VolumeOptions, 0, len(req.Volumes))
	for _, volume := range req.Volumes {
		volumes = append(volumes, manager.VolumeOptions{
			Serial: volume.Serial,
			Path:   volume.Path,
		})
	}

	vmId, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmId))

	err = s.manager.ModifyVm(ctx, manager.ModifyVmOptions{
		Id:           vmId,
		CpuCores:     req.Spec.CpuCores,
		RamBytes:     req.Spec.RamBytes,
		DiskBytes:    req.Spec.DiskBytes,
		ReadonlyDisk: req.ReadonlyDisk,
		Networks:     networks,
		Volumes:      volumes,
		CloudInit: manager.CloudInitOptions{
			Vendor:  req.CloudInit.Vendor,
			Meta:    req.CloudInit.Meta,
			User:    req.CloudInit.User,
			Network: req.CloudInit.Network,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("creating vm: %w", err)
	}

	return &qemumanager.ModifyVmResponse{}, nil
}

func (s *QemuServiceServer) StartVm(ctx context.Context, req *qemumanager.StartVmRequest) (*qemumanager.StartVmResponse, error) {
	vmId, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmId))

	volumes := make([]manager.VolumeOptions, 0, len(req.Volumes))
	for _, volume := range req.Volumes {
		volumes = append(volumes, manager.VolumeOptions{
			Serial: volume.Serial,
			Path:   volume.Path,
		})
	}

	err = s.manager.StartVm(ctx, vmId, volumes)
	if err != nil {
		return nil, fmt.Errorf("starting vm: %w", err)
	}

	return &qemumanager.StartVmResponse{}, nil
}

func (s *QemuServiceServer) StopVm(ctx context.Context, req *qemumanager.StopVmRequest) (*qemumanager.StopVmResponse, error) {
	vmId, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmId))

	err = s.manager.StopVm(ctx, vmId)
	if err != nil {
		return nil, fmt.Errorf("stopping vm: %w", err)
	}

	return &qemumanager.StopVmResponse{}, nil
}

func (s *QemuServiceServer) RestartVm(ctx context.Context, req *qemumanager.RestartVmRequest) (*qemumanager.RestartVmResponse, error) {
	vmId, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmId))

	err = s.manager.RestartVm(ctx, vmId)
	if err != nil {
		return nil, fmt.Errorf("starting vm: %w", err)
	}

	return &qemumanager.RestartVmResponse{}, nil
}

func (s *QemuServiceServer) DeleteVm(ctx context.Context, req *qemumanager.DeleteVmRequest) (*qemumanager.DeleteVmResponse, error) {
	vmId, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmId))

	err = s.manager.DeleteVm(ctx, vmId)
	if err != nil {
		return nil, fmt.Errorf("deleting vm: %w", err)
	}

	return &qemumanager.DeleteVmResponse{}, nil
}

func (s *QemuServiceServer) GetVms(ctx context.Context, request *qemumanager.GetVmsRequest) (*qemumanager.GetVmsResponse, error) {
	// TODO implement me
	panic("implement me")
}

func (s *QemuServiceServer) StartTerminalServer(_ context.Context, req *qemumanager.StartTerminalServerRequest) (*qemumanager.StartTerminalServerResponse, error) {
	vmId, err := uuid.Parse(req.GetVmId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.GetVmId(), err)
	}

	err = s.manager.StartTerminalServer(vmId)
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	return &qemumanager.StartTerminalServerResponse{}, nil
}

func (s *QemuServiceServer) ListVmStates(ctx context.Context, _ *qemumanager.ListVmStatesRequest) (*qemumanager.ListVmStatesResponse, error) {
	response := &qemumanager.ListVmStatesResponse{}

	for _, info := range s.manager.ListVmStates(ctx) {
		state, err := mapPowerState(info.State)
		if err != nil {
			return nil, err
		}

		response.States = append(response.States, &qemumanager.VmStateEntry{
			Id:    info.Id.String(),
			State: state,
		})
	}

	return response, nil
}

func mapPowerState(status driver.Status) (qemumanager.VmPowerState, error) {
	switch status {
	case driver.Unknown:
		return qemumanager.VmPowerState_Unknown, nil
	case driver.Uninitialized:
		return qemumanager.VmPowerState_Uninitialized, nil
	case driver.Stopped:
		return qemumanager.VmPowerState_Stopped, nil
	case driver.Running:
		return qemumanager.VmPowerState_Running, nil
	case driver.Paused:
		return qemumanager.VmPowerState_Paused, nil
	default:
		return 0, fmt.Errorf("unknown driver status: %s", status)
	}
}
