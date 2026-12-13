package api

import (
	"beanstack/api/qemumanager"
	"beanstack/api/qemumanager/qemumanagerconnect"
	"beanstack/internal/qemumanager/manager"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"net"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/gwenya/qemu-driver/driver"
)

type QemuServiceServer struct {
	qemumanagerconnect.UnimplementedQemuServiceHandler

	manager manager.Manager
}

func NewQemuServiceServer() *QemuServiceServer {
	return &QemuServiceServer{
		manager: manager.Instance,
	}
}

func (s *QemuServiceServer) CreateVM(ctx context.Context, req *connect.Request[qemumanager.CreateVMRequest]) (*connect.Response[qemumanager.CreateVMResponse], error) {
	networks := make([]manager.NetworkOptions, 0, len(req.Msg.Networks))
	for _, network := range req.Msg.Networks {
		macAddr, err := net.ParseMAC(network.MacAddress)
		if err != nil {
			return nil, fmt.Errorf("parsing mac address %q: %w", network.MacAddress, err)
		}

		networks = append(networks, manager.NetworkOptions{
			AdapterName: network.AdapterName,
			MacAddress:  macAddr,
		})
	}

	vmID, err := uuid.Parse(req.Msg.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmID))

	err = s.manager.CreateVM(ctx, manager.CreateVMOptions{
		ID:           vmID,
		CPUCores:     req.Msg.Spec.CpuCores,
		RAMBytes:     req.Msg.Spec.RamBytes,
		DiskBytes:    req.Msg.Spec.DiskBytes,
		ReadonlyDisk: req.Msg.ReadonlyDisk,
		Image:        req.Msg.Image,
		Networks:     networks,
		CloudInit: manager.CloudInitOptions{
			Vendor:  req.Msg.CloudInit.Vendor,
			Meta:    req.Msg.CloudInit.Meta,
			User:    req.Msg.CloudInit.User,
			Network: req.Msg.CloudInit.Network,
		},
		SerialNumber: req.Msg.GetSerialNumber(),
	})
	if err != nil {
		return nil, fmt.Errorf("creating vm: %w", err)
	}

	return connect.NewResponse(&qemumanager.CreateVMResponse{}), nil
}

func (s *QemuServiceServer) ModifyVM(ctx context.Context, req *connect.Request[qemumanager.ModifyVMRequest]) (*connect.Response[qemumanager.ModifyVMResponse], error) {
	networks := make([]manager.NetworkOptions, 0, len(req.Msg.Networks))
	for _, network := range req.Msg.Networks {
		macAddr, err := net.ParseMAC(network.MacAddress)
		if err != nil {
			return nil, fmt.Errorf("parsing mac address %q: %w", network.MacAddress, err)
		}

		networks = append(networks, manager.NetworkOptions{
			AdapterName: network.AdapterName,
			MacAddress:  macAddr,
		})
	}

	volumes := make([]manager.VolumeOptions, 0, len(req.Msg.Volumes))
	for _, volume := range req.Msg.Volumes {
		volumes = append(volumes, manager.VolumeOptions{
			Serial: volume.Serial,
			Path:   volume.Path,
		})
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
		Volumes:      volumes,
		CloudInit: manager.CloudInitOptions{
			Vendor:  req.Msg.CloudInit.Vendor,
			Meta:    req.Msg.CloudInit.Meta,
			User:    req.Msg.CloudInit.User,
			Network: req.Msg.CloudInit.Network,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("creating vm: %w", err)
	}

	return connect.NewResponse(&qemumanager.ModifyVMResponse{}), nil
}

func (s *QemuServiceServer) StartVM(ctx context.Context, req *connect.Request[qemumanager.StartVMRequest]) (*connect.Response[qemumanager.StartVMResponse], error) {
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

	return connect.NewResponse(&qemumanager.StartVMResponse{}), nil
}

func (s *QemuServiceServer) StopVM(ctx context.Context, req *connect.Request[qemumanager.StopVMRequest]) (*connect.Response[qemumanager.StopVMResponse], error) {
	vmID, err := uuid.Parse(req.Msg.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmID))

	err = s.manager.StopVM(ctx, vmID)
	if err != nil {
		return nil, fmt.Errorf("stopping vm: %w", err)
	}

	return connect.NewResponse(&qemumanager.StopVMResponse{}), nil
}

func (s *QemuServiceServer) RestartVM(ctx context.Context, req *connect.Request[qemumanager.RestartVMRequest]) (*connect.Response[qemumanager.RestartVMResponse], error) {
	vmID, err := uuid.Parse(req.Msg.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmID))

	err = s.manager.RestartVM(ctx, vmID)
	if err != nil {
		return nil, fmt.Errorf("starting vm: %w", err)
	}

	return connect.NewResponse(&qemumanager.RestartVMResponse{}), nil
}

func (s *QemuServiceServer) DeleteVM(ctx context.Context, req *connect.Request[qemumanager.DeleteVMRequest]) (*connect.Response[qemumanager.DeleteVMResponse], error) {
	vmID, err := uuid.Parse(req.Msg.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", vmID))

	err = s.manager.DeleteVM(ctx, vmID)
	if err != nil {
		return nil, fmt.Errorf("deleting vm: %w", err)
	}

	return connect.NewResponse(&qemumanager.DeleteVMResponse{}), nil
}

func (s *QemuServiceServer) GetVms(_ context.Context, _ *connect.Request[qemumanager.GetVmsRequest]) (*connect.Response[qemumanager.GetVmsResponse], error) {
	// TODO implement me
	panic("implement me")
}

func (s *QemuServiceServer) StartTerminalServer(ctx context.Context, req *connect.Request[qemumanager.StartTerminalServerRequest]) (*connect.Response[qemumanager.StartTerminalServerResponse], error) {
	vmID, err := uuid.Parse(req.Msg.GetVmId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetVmId(), err)
	}

	err = s.manager.StartTerminalServer(ctx, vmID)
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	return connect.NewResponse(&qemumanager.StartTerminalServerResponse{}), nil
}

func (s *QemuServiceServer) ListVMStates(ctx context.Context, _ *connect.Request[qemumanager.ListVMStatesRequest]) (*connect.Response[qemumanager.ListVMStatesResponse], error) {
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

	return connect.NewResponse(response), nil
}

func mapPowerState(status driver.Status) (qemumanager.VmPowerState, error) {
	switch status {
	case driver.Unknown:
		return qemumanager.VmPowerState_VM_POWER_STATE_UNKNOWN, nil
	case driver.Uninitialized:
		return qemumanager.VmPowerState_VM_POWER_STATE_UNINITIALIZED, nil
	case driver.Stopped:
		return qemumanager.VmPowerState_VM_POWER_STATE_STOPPED, nil
	case driver.Running:
		return qemumanager.VmPowerState_VM_POWER_STATE_RUNNING, nil
	case driver.Paused:
		return qemumanager.VmPowerState_VM_POWER_STATE_PAUSED, nil
	default:
		return 0, fmt.Errorf("unknown driver status: %s", status)
	}
}
