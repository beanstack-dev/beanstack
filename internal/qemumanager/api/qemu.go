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

func (s *QemuServiceServer) CreateVM(ctx context.Context, req *qemumanager.CreateVMRequest) (*qemumanager.CreateVMResponse, error) {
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

	vmID, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmID))

	err = s.manager.CreateVM(ctx, manager.CreateVMOptions{
		ID:           vmID,
		CPUCores:     req.Spec.CpuCores,
		RAMBytes:     req.Spec.RamBytes,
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

	return &qemumanager.CreateVMResponse{}, nil
}

func (s *QemuServiceServer) ModifyVM(ctx context.Context, req *qemumanager.ModifyVMRequest) (*qemumanager.ModifyVMResponse, error) {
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

	vmID, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmID))

	err = s.manager.ModifyVM(ctx, manager.ModifyVMOptions{
		ID:           vmID,
		CPUCores:     req.Spec.CpuCores,
		RAMBytes:     req.Spec.RamBytes,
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

	return &qemumanager.ModifyVMResponse{}, nil
}

func (s *QemuServiceServer) StartVM(ctx context.Context, req *qemumanager.StartVMRequest) (*qemumanager.StartVMResponse, error) {
	vmID, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmID))

	volumes := make([]manager.VolumeOptions, 0, len(req.Volumes))
	for _, volume := range req.Volumes {
		volumes = append(volumes, manager.VolumeOptions{
			Serial: volume.Serial,
			Path:   volume.Path,
		})
	}

	err = s.manager.StartVM(ctx, vmID, volumes)
	if err != nil {
		return nil, fmt.Errorf("starting vm: %w", err)
	}

	return &qemumanager.StartVMResponse{}, nil
}

func (s *QemuServiceServer) StopVM(ctx context.Context, req *qemumanager.StopVMRequest) (*qemumanager.StopVMResponse, error) {
	vmID, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmID))

	err = s.manager.StopVM(ctx, vmID)
	if err != nil {
		return nil, fmt.Errorf("stopping vm: %w", err)
	}

	return &qemumanager.StopVMResponse{}, nil
}

func (s *QemuServiceServer) RestartVM(ctx context.Context, req *qemumanager.RestartVMRequest) (*qemumanager.RestartVMResponse, error) {
	vmID, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmID))

	err = s.manager.RestartVM(ctx, vmID)
	if err != nil {
		return nil, fmt.Errorf("starting vm: %w", err)
	}

	return &qemumanager.RestartVMResponse{}, nil
}

func (s *QemuServiceServer) DeleteVM(ctx context.Context, req *qemumanager.DeleteVMRequest) (*qemumanager.DeleteVMResponse, error) {
	vmID, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmID))

	err = s.manager.DeleteVM(ctx, vmID)
	if err != nil {
		return nil, fmt.Errorf("deleting vm: %w", err)
	}

	return &qemumanager.DeleteVMResponse{}, nil
}

func (s *QemuServiceServer) GetVms(_ context.Context, _ *qemumanager.GetVmsRequest) (*qemumanager.GetVmsResponse, error) {
	// TODO implement me
	panic("implement me")
}

func (s *QemuServiceServer) StartTerminalServer(_ context.Context, req *qemumanager.StartTerminalServerRequest) (*qemumanager.StartTerminalServerResponse, error) {
	vmID, err := uuid.Parse(req.GetVmId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.GetVmId(), err)
	}

	err = s.manager.StartTerminalServer(vmID)
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	return &qemumanager.StartTerminalServerResponse{}, nil
}

func (s *QemuServiceServer) ListVMStates(ctx context.Context, _ *qemumanager.ListVMStatesRequest) (*qemumanager.ListVMStatesResponse, error) {
	response := &qemumanager.ListVMStatesResponse{}

	for _, info := range s.manager.ListVMStates(ctx) {
		state, err := mapPowerState(info.State)
		if err != nil {
			return nil, err
		}

		response.States = append(response.States, &qemumanager.VmStateEntry{
			Id:    info.ID.String(),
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
