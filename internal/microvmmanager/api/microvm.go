package api

import (
	"beanstack/api/microvmmanager"
	"beanstack/api/types"
	"beanstack/internal/microvmmanager/driver"
	"beanstack/internal/microvmmanager/manager"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"net"

	"github.com/google/uuid"
)

func initModeOf(mode types.InitMode) (manager.InitMode, error) {
	switch mode {
	case types.InitMode_InitImage:
		return manager.InitModeImage, nil

	case types.InitMode_InitBeanstack:
		return manager.InitModeBeanstack, nil

	default:
		return "", fmt.Errorf("unknown init mode: %s", mode)
	}
}

type MicroVmServiceServer struct {
	microvmmanager.UnimplementedMicroVmServiceServer

	manager manager.Manager
}

func NewMicroVmServiceServer() *MicroVmServiceServer {
	return &MicroVmServiceServer{
		manager: manager.Instance,
	}
}

func (s *MicroVmServiceServer) CreateVm(ctx context.Context, req *microvmmanager.CreateVmRequest) (*microvmmanager.CreateVmResponse, error) {
	networks, err := toNetworkOptions(req.Networks)
	if err != nil {
		return nil, err
	}

	vmId, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmId))

	initMode, err := initModeOf(req.GetInitMode())
	if err != nil {
		return nil, err
	}

	err = s.manager.CreateVm(ctx, manager.CreateVmOptions{
		Id:           vmId,
		CpuCores:     req.Spec.CpuCores,
		RamBytes:     req.Spec.RamBytes,
		DiskBytes:    req.Spec.DiskBytes,
		ReadonlyDisk: req.ReadonlyDisk,
		Kernel:       req.Kernel,
		InitMode:     initMode,
		CloudInit: manager.CloudInitOptions{
			Meta:    req.GetCloudInit().GetMeta(),
			Vendor:  req.GetCloudInit().GetVendor(),
			User:    req.GetCloudInit().GetUser(),
			Network: req.GetCloudInit().GetNetwork(),
		},
		ImageMetadata: req.GetImageMetadata(),
		Image:         req.Image,
		Networks:      networks,
		SerialNumber:  req.GetSerialNumber(),
	})
	if err != nil {
		return nil, fmt.Errorf("creating vm: %w", err)
	}

	return &microvmmanager.CreateVmResponse{}, nil
}

func (s *MicroVmServiceServer) ModifyVm(ctx context.Context, req *microvmmanager.ModifyVmRequest) (*microvmmanager.ModifyVmResponse, error) {
	networks, err := toNetworkOptions(req.Networks)
	if err != nil {
		return nil, err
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
	})
	if err != nil {
		return nil, fmt.Errorf("modifying vm: %w", err)
	}

	return &microvmmanager.ModifyVmResponse{}, nil
}

func (s *MicroVmServiceServer) StartVm(ctx context.Context, req *microvmmanager.StartVmRequest) (*microvmmanager.StartVmResponse, error) {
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

	return &microvmmanager.StartVmResponse{}, nil
}

func (s *MicroVmServiceServer) StopVm(ctx context.Context, req *microvmmanager.StopVmRequest) (*microvmmanager.StopVmResponse, error) {
	vmId, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmId))

	err = s.manager.StopVm(ctx, vmId)
	if err != nil {
		return nil, fmt.Errorf("stopping vm: %w", err)
	}

	return &microvmmanager.StopVmResponse{}, nil
}

func (s *MicroVmServiceServer) RestartVm(ctx context.Context, req *microvmmanager.RestartVmRequest) (*microvmmanager.RestartVmResponse, error) {
	vmId, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmId))

	err = s.manager.RestartVm(ctx, vmId)
	if err != nil {
		return nil, fmt.Errorf("restarting vm: %w", err)
	}

	return &microvmmanager.RestartVmResponse{}, nil
}

func (s *MicroVmServiceServer) DeleteVm(ctx context.Context, req *microvmmanager.DeleteVmRequest) (*microvmmanager.DeleteVmResponse, error) {
	vmId, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmId))

	err = s.manager.DeleteVm(ctx, vmId)
	if err != nil {
		return nil, fmt.Errorf("deleting vm: %w", err)
	}

	return &microvmmanager.DeleteVmResponse{}, nil
}

func (s *MicroVmServiceServer) GetVms(_ context.Context, _ *microvmmanager.GetVmsRequest) (*microvmmanager.GetVmsResponse, error) {
	// TODO implement me
	panic("implement me")
}

func (s *MicroVmServiceServer) StartTerminalServer(_ context.Context, req *microvmmanager.StartTerminalServerRequest) (*microvmmanager.StartTerminalServerResponse, error) {
	vmId, err := uuid.Parse(req.GetVmId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.GetVmId(), err)
	}

	err = s.manager.StartTerminalServer(vmId)
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	return &microvmmanager.StartTerminalServerResponse{}, nil
}

func toNetworkOptions(networks []*microvmmanager.NetworkAdapterInfo) ([]manager.NetworkOptions, error) {
	options := make([]manager.NetworkOptions, 0, len(networks))
	for _, network := range networks {
		macAddr, err := net.ParseMAC(network.MacAddress)
		if err != nil {
			return nil, fmt.Errorf("parsing mac address %q: %w", network.MacAddress, err)
		}

		options = append(options, manager.NetworkOptions{
			AdapterName: network.AdapterName,
			MacAddress:  macAddr,
		})
	}

	return options, nil
}

func (s *MicroVmServiceServer) ListVmStates(ctx context.Context, _ *microvmmanager.ListVmStatesRequest) (*microvmmanager.ListVmStatesResponse, error) {
	response := &microvmmanager.ListVmStatesResponse{}

	for _, info := range s.manager.ListVmStates(ctx) {
		state, err := mapPowerState(info.State)
		if err != nil {
			return nil, err
		}

		response.States = append(response.States, &microvmmanager.VmStateEntry{
			Id:    info.Id.String(),
			State: state,
		})
	}

	return response, nil
}

func mapPowerState(status driver.Status) (microvmmanager.VmPowerState, error) {
	switch status {
	case driver.Unknown:
		return microvmmanager.VmPowerState_Unknown, nil
	case driver.Uninitialized:
		return microvmmanager.VmPowerState_Uninitialized, nil
	case driver.Stopped:
		return microvmmanager.VmPowerState_Stopped, nil
	case driver.Running:
		return microvmmanager.VmPowerState_Running, nil
	case driver.Paused:
		return microvmmanager.VmPowerState_Paused, nil
	default:
		return 0, fmt.Errorf("unknown driver status: %s", status)
	}
}
