package api

import (
	"beanstack/api/microvmmanager"
	"beanstack/api/microvmmanager/microvmmanagerconnect"
	"beanstack/api/types"
	"beanstack/internal/microvmmanager/driver"
	"beanstack/internal/microvmmanager/manager"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"net"

	"connectrpc.com/connect"
	"github.com/google/uuid"
)

func initModeOf(mode types.InitMode) (manager.InitMode, error) {
	switch mode {
	case types.InitMode_INIT_MODE_IMAGE:
		return manager.InitModeImage, nil

	case types.InitMode_INIT_MODE_BEANSTACK:
		return manager.InitModeBeanstack, nil

	default:
		return "", fmt.Errorf("unknown init mode: %s", mode)
	}
}

type MicroVMServiceServer struct {
	microvmmanagerconnect.UnimplementedMicroVmServiceHandler

	manager manager.Manager
}

func NewMicroVMServiceServer() *MicroVMServiceServer {
	return &MicroVMServiceServer{
		manager: manager.Instance,
	}
}

func (s *MicroVMServiceServer) CreateVM(ctx context.Context, req *connect.Request[microvmmanager.CreateVMRequest]) (*connect.Response[microvmmanager.CreateVMResponse], error) {
	networks, err := toNetworkOptions(req.Msg.Networks)
	if err != nil {
		return nil, err
	}

	vmID, err := uuid.Parse(req.Msg.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmID))

	initMode, err := initModeOf(req.Msg.GetInitMode())
	if err != nil {
		return nil, err
	}

	err = s.manager.CreateVM(ctx, manager.CreateVMOptions{
		ID:           vmID,
		CPUCores:     req.Msg.Spec.CpuCores,
		RAMBytes:     req.Msg.Spec.RamBytes,
		DiskBytes:    req.Msg.Spec.DiskBytes,
		ReadonlyDisk: req.Msg.ReadonlyDisk,
		Kernel:       req.Msg.Kernel,
		InitMode:     initMode,
		CloudInit: manager.CloudInitOptions{
			Meta:    req.Msg.GetCloudInit().GetMeta(),
			Vendor:  req.Msg.GetCloudInit().GetVendor(),
			User:    req.Msg.GetCloudInit().GetUser(),
			Network: req.Msg.GetCloudInit().GetNetwork(),
		},
		ImageMetadata: req.Msg.GetImageMetadata(),
		Image:         req.Msg.Image,
		Networks:      networks,
		SerialNumber:  req.Msg.GetSerialNumber(),
	})
	if err != nil {
		return nil, fmt.Errorf("creating vm: %w", err)
	}

	return connect.NewResponse(&microvmmanager.CreateVMResponse{}), nil
}

func (s *MicroVMServiceServer) ModifyVM(ctx context.Context, req *connect.Request[microvmmanager.ModifyVMRequest]) (*connect.Response[microvmmanager.ModifyVMResponse], error) {
	networks, err := toNetworkOptions(req.Msg.Networks)
	if err != nil {
		return nil, err
	}

	vmID, err := uuid.Parse(req.Msg.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmID))

	err = s.manager.ModifyVM(ctx, manager.ModifyVMOptions{
		ID:           vmID,
		CPUCores:     req.Msg.Spec.CpuCores,
		RAMBytes:     req.Msg.Spec.RamBytes,
		DiskBytes:    req.Msg.Spec.DiskBytes,
		ReadonlyDisk: req.Msg.ReadonlyDisk,
		Networks:     networks,
	})
	if err != nil {
		return nil, fmt.Errorf("modifying vm: %w", err)
	}

	return connect.NewResponse(&microvmmanager.ModifyVMResponse{}), nil
}

func (s *MicroVMServiceServer) StartVM(ctx context.Context, req *connect.Request[microvmmanager.StartVMRequest]) (*connect.Response[microvmmanager.StartVMResponse], error) {
	vmID, err := uuid.Parse(req.Msg.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmID))

	volumes := make([]manager.VolumeOptions, 0, len(req.Msg.Volumes))
	for _, volume := range req.Msg.Volumes {
		volumes = append(volumes, manager.VolumeOptions{
			Serial: volume.Serial,
			Path:   volume.Path,
		})
	}

	err = s.manager.StartVM(ctx, vmID, volumes)
	if err != nil {
		return nil, fmt.Errorf("starting vm: %w", err)
	}

	return connect.NewResponse(&microvmmanager.StartVMResponse{}), nil
}

func (s *MicroVMServiceServer) StopVM(ctx context.Context, req *connect.Request[microvmmanager.StopVMRequest]) (*connect.Response[microvmmanager.StopVMResponse], error) {
	vmID, err := uuid.Parse(req.Msg.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmID))

	err = s.manager.StopVM(ctx, vmID)
	if err != nil {
		return nil, fmt.Errorf("stopping vm: %w", err)
	}

	return connect.NewResponse(&microvmmanager.StopVMResponse{}), nil
}

func (s *MicroVMServiceServer) RestartVM(ctx context.Context, req *connect.Request[microvmmanager.RestartVMRequest]) (*connect.Response[microvmmanager.RestartVMResponse], error) {
	vmID, err := uuid.Parse(req.Msg.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmID))

	err = s.manager.RestartVM(ctx, vmID)
	if err != nil {
		return nil, fmt.Errorf("restarting vm: %w", err)
	}

	return connect.NewResponse(&microvmmanager.RestartVMResponse{}), nil
}

func (s *MicroVMServiceServer) DeleteVM(ctx context.Context, req *connect.Request[microvmmanager.DeleteVMRequest]) (*connect.Response[microvmmanager.DeleteVMResponse], error) {
	vmID, err := uuid.Parse(req.Msg.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmID))

	err = s.manager.DeleteVM(ctx, vmID)
	if err != nil {
		return nil, fmt.Errorf("deleting vm: %w", err)
	}

	return connect.NewResponse(&microvmmanager.DeleteVMResponse{}), nil
}

func (s *MicroVMServiceServer) GetVms(_ context.Context, _ *connect.Request[microvmmanager.GetVmsRequest]) (*connect.Response[microvmmanager.GetVmsResponse], error) {
	// TODO implement me
	panic("implement me")
}

func (s *MicroVMServiceServer) StartTerminalServer(ctx context.Context, req *connect.Request[microvmmanager.StartTerminalServerRequest]) (*connect.Response[microvmmanager.StartTerminalServerResponse], error) {
	vmID, err := uuid.Parse(req.Msg.GetVmId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetVmId(), err)
	}

	err = s.manager.StartTerminalServer(ctx, vmID)
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	return connect.NewResponse(&microvmmanager.StartTerminalServerResponse{}), nil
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

func (s *MicroVMServiceServer) ListVMStates(ctx context.Context, _ *connect.Request[microvmmanager.ListVMStatesRequest]) (*connect.Response[microvmmanager.ListVMStatesResponse], error) {
	response := &microvmmanager.ListVMStatesResponse{}

	for _, info := range s.manager.ListVMStates(ctx) {
		state, err := mapPowerState(info.State)
		if err != nil {
			return nil, err
		}

		response.States = append(response.States, &microvmmanager.VmStateEntry{
			Id:    info.ID.String(),
			State: state,
		})
	}

	return connect.NewResponse(response), nil
}

func mapPowerState(status driver.Status) (microvmmanager.VmPowerState, error) {
	switch status {
	case driver.Unknown:
		return microvmmanager.VmPowerState_VM_POWER_STATE_UNKNOWN, nil
	case driver.Uninitialized:
		return microvmmanager.VmPowerState_VM_POWER_STATE_UNINITIALIZED, nil
	case driver.Stopped:
		return microvmmanager.VmPowerState_VM_POWER_STATE_STOPPED, nil
	case driver.Running:
		return microvmmanager.VmPowerState_VM_POWER_STATE_RUNNING, nil
	case driver.Paused:
		return microvmmanager.VmPowerState_VM_POWER_STATE_PAUSED, nil
	default:
		return 0, fmt.Errorf("unknown driver status: %s", status)
	}
}
