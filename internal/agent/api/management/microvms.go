package management

import (
	proto "beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	protoTypes "beanstack/api/types"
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

type MicroVMServiceServer struct {
	managementconnect.UnimplementedMicroVmServiceHandler
	mediator mediatr.Mediator
}

func NewMicroVMServiceServer(mediator mediatr.Mediator) *MicroVMServiceServer {
	return &MicroVMServiceServer{mediator: mediator}
}

func (s *MicroVMServiceServer) CreateMicroVM(ctx context.Context, req *connect.Request[proto.CreateMicroVMRequest]) (*connect.Response[proto.CreateMicroVMResponse], error) {
	microVMID, err := uuid.Parse(req.Msg.GetMicroVmId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetMicroVmId(), err)
	}

	networks, err := networkInfosOf(req.Msg.GetNetworks())
	if err != nil {
		return nil, err
	}

	initMode, err := initModeOf(req.Msg.GetInitMode())
	if err != nil {
		return nil, err
	}

	_, err = mediatr.Send[commands.CreateMicroVMResult](ctx, s.mediator, commands.CreateMicroVMCommand{
		ID:            microVMID,
		Image:         req.Msg.GetImage(),
		ImageMetadata: req.Msg.GetImageMetadata(),
		Kernel:        req.Msg.GetKernel(),
		InitMode:      initMode,
		CPUCores:      req.Msg.GetMachineSpec().GetCpuCores(),
		RAMBytes:      req.Msg.GetMachineSpec().GetRamBytes(),
		DiskBytes:     req.Msg.GetMachineSpec().GetDiskBytes(),
		ReadonlyDisk:  req.Msg.GetReadonlyDisk(),
		Networks:      networks,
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

	return connect.NewResponse(&proto.CreateMicroVMResponse{}), nil
}

func (s *MicroVMServiceServer) ModifyMicroVM(_ context.Context, _ *connect.Request[proto.ModifyMicroVMRequest]) (*connect.Response[proto.ModifyMicroVMResponse], error) {
	panic("implement me")
}

func (s *MicroVMServiceServer) StartMicroVM(ctx context.Context, req *connect.Request[proto.StartMicroVMRequest]) (*connect.Response[proto.StartMicroVMResponse], error) {
	_, err := mediatr.Send[commands.StartMicroVMResult](ctx, s.mediator, commands.StartMicroVMCommand{
		ID:      req.Msg.GetMicroVmId(),
		Volumes: req.Msg.GetVolumes(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.StartMicroVMResponse{}), nil
}

func (s *MicroVMServiceServer) StopMicroVM(ctx context.Context, req *connect.Request[proto.StopMicroVMRequest]) (*connect.Response[proto.StopMicroVMResponse], error) {
	_, err := mediatr.Send[commands.StopMicroVMResult](ctx, s.mediator, commands.StopMicroVMCommand{
		ID: req.Msg.GetMicroVmId(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.StopMicroVMResponse{}), nil
}

func (s *MicroVMServiceServer) RestartMicroVM(ctx context.Context, req *connect.Request[proto.RestartMicroVMRequest]) (*connect.Response[proto.RestartMicroVMResponse], error) {
	_, err := mediatr.Send[commands.RestartMicroVMResult](ctx, s.mediator, commands.RestartMicroVMCommand{
		ID: req.Msg.GetMicroVmId(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.RestartMicroVMResponse{}), nil
}

func (s *MicroVMServiceServer) DeleteMicroVM(ctx context.Context, req *connect.Request[proto.DeleteMicroVMRequest]) (*connect.Response[proto.DeleteMicroVMResponse], error) {
	_, err := mediatr.Send[commands.DeleteMicroVMResult](ctx, s.mediator, commands.DeleteMicroVMCommand{
		ID: req.Msg.GetMicroVmId(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.DeleteMicroVMResponse{}), nil
}

func (s *MicroVMServiceServer) OpenSerialConsole(ctx context.Context, req *connect.Request[proto.OpenMicrovmSerialConsoleRequest]) (*connect.Response[proto.OpenMicrovmSerialConsoleResponse], error) {
	instanceID, err := uuid.Parse(req.Msg.GetInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetInstanceId(), err)
	}

	result, err := mediatr.Send[commands.OpenMicroVMSerialConsoleResult](ctx, s.mediator, commands.OpenMicroVMSerialConsoleCommand{
		InstanceID: instanceID,
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.OpenMicrovmSerialConsoleResponse{
		Port: int32(result.Port), //nolint:gosec // TCP ports from a bound listener are at most 65535.
	}), nil
}

func (s *MicroVMServiceServer) GetMicroVM(ctx context.Context, req *connect.Request[proto.GetMicroVMRequest]) (*connect.Response[proto.GetMicroVMResponse], error) {
	microVMID, err := uuid.Parse(req.Msg.GetMicroVmId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetMicroVmId(), err)
	}

	result, err := mediatr.Send[queries.GetMicroVMResult](ctx, s.mediator, queries.GetMicroVMQuery{ID: microVMID})
	if err != nil {
		return nil, err
	}

	placementStatus, err := mapMicroVMPlacementStatus(result.MicroVM.GetPlacementStatus())
	if err != nil {
		return nil, err
	}

	state, err := mapMicroVMState(result.MicroVM.GetState())
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.GetMicroVMResponse{
		PlacementStatus: placementStatus,
		PlacementError:  result.MicroVM.GetPlacementError(),
		State:           state,
	}), nil
}

func initModeOf(mode protoTypes.InitMode) (repositories.InitMode, error) {
	switch mode {
	case protoTypes.InitMode_INIT_MODE_IMAGE:
		return repositories.InitModeImage, nil

	case protoTypes.InitMode_INIT_MODE_BEANSTACK:
		return repositories.InitModeBeanstack, nil

	default:
		return "", fmt.Errorf("unknown init mode: %s", mode)
	}
}

func mapMicroVMState(state types.MicroVMState) (proto.InstanceState, error) {
	switch state {
	case types.MicroVMStateRunning:
		return proto.InstanceState_INSTANCE_STATE_RUNNING, nil
	case types.MicroVMStateStopped:
		return proto.InstanceState_INSTANCE_STATE_STOPPED, nil
	default:
		return 0, fmt.Errorf("unknown microvm state: %s", state)
	}
}

func mapMicroVMPlacementStatus(status repositories.MicroVMPlacementStatus) (proto.VmPlacementStatus, error) {
	switch status {
	case repositories.MicroVMPlacementStatusPending:
		return proto.VmPlacementStatus_VM_PLACEMENT_STATUS_PENDING, nil
	case repositories.MicroVMPlacementStatusPlaced:
		return proto.VmPlacementStatus_VM_PLACEMENT_STATUS_PLACED, nil
	case repositories.MicroVMPlacementStatusFailed:
		return proto.VmPlacementStatus_VM_PLACEMENT_STATUS_FAILED, nil
	default:
		return 0, fmt.Errorf("unknown placement status: %s", status)
	}
}
