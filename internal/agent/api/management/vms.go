package management

import (
	proto "beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	"beanstack/internal/agent/commands"
	"beanstack/internal/agent/queries"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/types"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/mediatr"
	"github.com/google/uuid"
)

type VMServiceServer struct {
	managementconnect.UnimplementedVmServiceHandler
	mediator mediatr.Mediator
}

func NewVMServiceServer(mediator mediatr.Mediator) *VMServiceServer {
	return &VMServiceServer{mediator: mediator}
}

func (s *VMServiceServer) CreateVM(ctx context.Context, req *connect.Request[proto.CreateVMRequest]) (*connect.Response[proto.CreateVMResponse], error) {
	vmID, err := uuid.Parse(req.Msg.GetVmId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetVmId(), err)
	}

	networks, err := networkInfosOf(req.Msg.GetNetworks())
	if err != nil {
		return nil, err
	}

	_, err = mediatr.Send[commands.CreateVMResult](ctx, s.mediator, commands.CreateVMCommand{
		ID:           vmID,
		Image:        req.Msg.GetImage(),
		CPUCores:     req.Msg.GetMachineSpec().GetCpuCores(),
		RAMBytes:     req.Msg.GetMachineSpec().GetRamBytes(),
		DiskBytes:    req.Msg.GetMachineSpec().GetDiskBytes(),
		ReadonlyDisk: req.Msg.GetReadonlyDisk(),
		Networks:     networks,
		CloudInit: commands.CloudInit{
			Meta:    req.Msg.GetCloudInit().GetMeta(),
			Vendor:  req.Msg.GetCloudInit().GetVendor(),
			User:    req.Msg.GetCloudInit().GetUser(),
			Network: req.Msg.GetCloudInit().GetNetwork(),
		},
		StartImmediately: req.Msg.GetStartImmediately(),
		SerialNumber:     req.Msg.GetSerialNumber(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.CreateVMResponse{}), nil
}

func (s *VMServiceServer) ModifyVM(_ context.Context, _ *connect.Request[proto.ModifyVMRequest]) (*connect.Response[proto.ModifyVMResponse], error) {
	panic("implement me")
}

func (s *VMServiceServer) StartVM(ctx context.Context, req *connect.Request[proto.StartVMRequest]) (*connect.Response[proto.StartVMResponse], error) {
	_, err := mediatr.Send[commands.StartVMResult](ctx, s.mediator, commands.StartVMCommand{
		ID:      req.Msg.GetVmId(),
		Volumes: req.Msg.GetVolumes(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.StartVMResponse{}), nil
}

func (s *VMServiceServer) StopVM(ctx context.Context, req *connect.Request[proto.StopVMRequest]) (*connect.Response[proto.StopVMResponse], error) {
	_, err := mediatr.Send[commands.StopVMResult](ctx, s.mediator, commands.StopVMCommand{
		ID: req.Msg.GetVmId(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.StopVMResponse{}), nil
}

func (s *VMServiceServer) RestartVM(ctx context.Context, req *connect.Request[proto.RestartVMRequest]) (*connect.Response[proto.RestartVMResponse], error) {
	_, err := mediatr.Send[commands.RestartVMResult](ctx, s.mediator, commands.RestartVMCommand{
		ID: req.Msg.GetVmId(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.RestartVMResponse{}), nil
}

func (s *VMServiceServer) DeleteVM(ctx context.Context, req *connect.Request[proto.DeleteVMRequest]) (*connect.Response[proto.DeleteVMResponse], error) {
	_, err := mediatr.Send[commands.DeleteVMResult](ctx, s.mediator, commands.DeleteVMCommand{
		ID: req.Msg.GetVmId(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.DeleteVMResponse{}), nil
}

func (s *VMServiceServer) OpenSerialConsole(ctx context.Context, req *connect.Request[proto.OpenVmSerialConsoleRequest]) (*connect.Response[proto.OpenVmSerialConsoleResponse], error) {
	instanceID, err := uuid.Parse(req.Msg.GetInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetInstanceId(), err)
	}

	result, err := mediatr.Send[commands.OpenVMSerialConsoleResult](ctx, s.mediator, commands.OpenVMSerialConsoleCommand{
		InstanceID: instanceID,
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.OpenVmSerialConsoleResponse{
		Port: int32(result.Port), //nolint:gosec // TCP ports from a bound listener are at most 65535.
	}), nil
}

func (s *VMServiceServer) GetVM(ctx context.Context, req *connect.Request[proto.GetVMRequest]) (*connect.Response[proto.GetVMResponse], error) {
	vmID, err := uuid.Parse(req.Msg.GetVmId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetVmId(), err)
	}

	result, err := mediatr.Send[queries.GetVMResult](ctx, s.mediator, queries.GetVMQuery{ID: vmID})
	if err != nil {
		return nil, err
	}

	placementStatus, err := mapPlacementStatus(result.VM.GetPlacementStatus())
	if err != nil {
		return nil, err
	}

	state, err := mapVMState(result.VM.GetState())
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.GetVMResponse{
		PlacementStatus: placementStatus,
		PlacementError:  result.VM.GetPlacementError(),
		State:           state,
	}), nil
}

func mapVMState(state types.VMState) (proto.InstanceState, error) {
	switch state {
	case types.VMStateRunning:
		return proto.InstanceState_INSTANCE_STATE_RUNNING, nil
	case types.VMStateStopped:
		return proto.InstanceState_INSTANCE_STATE_STOPPED, nil
	default:
		return 0, fmt.Errorf("unknown vm state: %s", state)
	}
}

func mapPlacementStatus(status repositories.VMPlacementStatus) (proto.VmPlacementStatus, error) {
	switch status {
	case repositories.VMPlacementStatusPending:
		return proto.VmPlacementStatus_VM_PLACEMENT_STATUS_PENDING, nil
	case repositories.VMPlacementStatusPlaced:
		return proto.VmPlacementStatus_VM_PLACEMENT_STATUS_PLACED, nil
	case repositories.VMPlacementStatusFailed:
		return proto.VmPlacementStatus_VM_PLACEMENT_STATUS_FAILED, nil
	default:
		return 0, fmt.Errorf("unknown placement status: %s", status)
	}
}
