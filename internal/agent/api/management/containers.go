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

type ContainerServiceServer struct {
	managementconnect.UnimplementedContainerServiceHandler
	mediator mediatr.Mediator
}

func NewContainerServiceServer(mediator mediatr.Mediator) *ContainerServiceServer {
	return &ContainerServiceServer{mediator: mediator}
}

func (s *ContainerServiceServer) CreateContainer(ctx context.Context, req *connect.Request[proto.CreateContainerRequest]) (*connect.Response[proto.CreateContainerResponse], error) {
	containerID, err := uuid.Parse(req.Msg.GetContainerId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetContainerId(), err)
	}

	var process *repositories.ContainerProcess

	if req.Msg.GetProcess() != nil {
		var terminal *bool
		if req.Msg.GetProcess().GetTerminal() != nil {
			terminal = &req.Msg.GetProcess().GetTerminal().Value
		}

		var noNewPrivileges *bool
		if req.Msg.GetProcess().GetNoNewPrivileges() != nil {
			noNewPrivileges = &req.Msg.GetProcess().GetNoNewPrivileges().Value
		}

		process = repositories.NewContainerProcess(
			req.Msg.GetProcess().GetArgs(),
			req.Msg.GetProcess().GetCwd(),
			req.Msg.GetProcess().GetEnv(),
			terminal,
			noNewPrivileges,
		)
	}

	networks, err := networkInfosOf(req.Msg.GetNetworks())
	if err != nil {
		return nil, err
	}

	_, err = mediatr.Send[commands.CreateContainerResult](ctx, s.mediator, commands.CreateContainerCommand{
		ID:               containerID,
		Image:            req.Msg.GetImage(),
		ImageMetadata:    req.Msg.GetImageMetadata(),
		CPUQuotaUs:       req.Msg.GetContainerSpec().GetCpuQuotaUs(),
		CPUPeriodUs:      req.Msg.GetContainerSpec().GetCpuPeriodUs(),
		MemoryLimitBytes: req.Msg.GetContainerSpec().GetMemoryLimitBytes(),
		ReadonlyRootfs:   req.Msg.GetReadonlyRootfs(),
		Hostname:         req.Msg.GetHostname(),
		Process:          process,
		Networks:         networks,
		StartImmediately: req.Msg.GetStartImmediately(),
		SerialNumber:     req.Msg.GetSerialNumber(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.CreateContainerResponse{}), nil
}

func (s *ContainerServiceServer) ModifyContainer(_ context.Context, _ *connect.Request[proto.ModifyContainerRequest]) (*connect.Response[proto.ModifyContainerResponse], error) {
	panic("implement me")
}

func (s *ContainerServiceServer) StartContainer(ctx context.Context, req *connect.Request[proto.StartContainerRequest]) (*connect.Response[proto.StartContainerResponse], error) {
	_, err := mediatr.Send[commands.StartContainerResult](ctx, s.mediator, commands.StartContainerCommand{
		ID:      req.Msg.GetContainerId(),
		Volumes: req.Msg.GetVolumes(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.StartContainerResponse{}), nil
}

func (s *ContainerServiceServer) StopContainer(ctx context.Context, req *connect.Request[proto.StopContainerRequest]) (*connect.Response[proto.StopContainerResponse], error) {
	_, err := mediatr.Send[commands.StopContainerResult](ctx, s.mediator, commands.StopContainerCommand{
		ID: req.Msg.GetContainerId(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.StopContainerResponse{}), nil
}

func (s *ContainerServiceServer) RestartContainer(ctx context.Context, req *connect.Request[proto.RestartContainerRequest]) (*connect.Response[proto.RestartContainerResponse], error) {
	_, err := mediatr.Send[commands.RestartContainerResult](ctx, s.mediator, commands.RestartContainerCommand{
		ID: req.Msg.GetContainerId(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.RestartContainerResponse{}), nil
}

func (s *ContainerServiceServer) DeleteContainer(ctx context.Context, req *connect.Request[proto.DeleteContainerRequest]) (*connect.Response[proto.DeleteContainerResponse], error) {
	_, err := mediatr.Send[commands.DeleteContainerResult](ctx, s.mediator, commands.DeleteContainerCommand{
		ID: req.Msg.GetContainerId(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.DeleteContainerResponse{}), nil
}

func (s *ContainerServiceServer) OpenSerialConsole(ctx context.Context, req *connect.Request[proto.OpenContainerConsoleRequest]) (*connect.Response[proto.OpenContainerConsoleResponse], error) {
	instanceID, err := uuid.Parse(req.Msg.GetInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetInstanceId(), err)
	}

	result, err := mediatr.Send[commands.OpenContainerSerialConsoleResult](ctx, s.mediator, commands.OpenContainerSerialConsoleCommand{
		InstanceID: instanceID,
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.OpenContainerConsoleResponse{
		Port: int32(result.Port), //nolint:gosec // TCP ports from a bound listener are at most 65535.
	}), nil
}

func (s *ContainerServiceServer) GetContainer(ctx context.Context, req *connect.Request[proto.GetContainerRequest]) (*connect.Response[proto.GetContainerResponse], error) {
	containerID, err := uuid.Parse(req.Msg.GetContainerId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetContainerId(), err)
	}

	result, err := mediatr.Send[queries.GetContainerResult](ctx, s.mediator, queries.GetContainerQuery{ID: containerID})
	if err != nil {
		return nil, err
	}

	placementStatus, err := mapContainerPlacementStatus(result.Container.GetPlacementStatus())
	if err != nil {
		return nil, err
	}

	state, err := mapContainerState(result.Container.GetState())
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.GetContainerResponse{
		PlacementStatus: placementStatus,
		PlacementError:  result.Container.GetPlacementError(),
		State:           state,
	}), nil
}

func mapContainerState(state types.ContainerState) (proto.InstanceState, error) {
	switch state {
	case types.ContainerStateRunning:
		return proto.InstanceState_INSTANCE_STATE_RUNNING, nil
	case types.ContainerStateStopped:
		return proto.InstanceState_INSTANCE_STATE_STOPPED, nil
	default:
		return 0, fmt.Errorf("unknown container state: %s", state)
	}
}

func mapContainerPlacementStatus(status repositories.ContainerPlacementStatus) (proto.VmPlacementStatus, error) {
	switch status {
	case repositories.ContainerPlacementStatusPending:
		return proto.VmPlacementStatus_VM_PLACEMENT_STATUS_PENDING, nil
	case repositories.ContainerPlacementStatusPlaced:
		return proto.VmPlacementStatus_VM_PLACEMENT_STATUS_PLACED, nil
	case repositories.ContainerPlacementStatusFailed:
		return proto.VmPlacementStatus_VM_PLACEMENT_STATUS_FAILED, nil
	default:
		return 0, fmt.Errorf("unknown placement status: %s", status)
	}
}
