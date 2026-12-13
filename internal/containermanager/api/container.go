package api

import (
	"beanstack/api/containermanager"
	"beanstack/api/containermanager/containermanagerconnect"
	"beanstack/internal/containermanager/manager"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/google/uuid"
)

type ContainerServiceServer struct {
	containermanagerconnect.UnimplementedContainerServiceHandler
}

func NewContainerServiceServer() *ContainerServiceServer {
	return &ContainerServiceServer{}
}

func (s *ContainerServiceServer) CreateContainer(ctx context.Context, req *connect.Request[containermanager.CreateContainerRequest]) (*connect.Response[containermanager.CreateContainerResponse], error) {
	id, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid container id %q: %w", req.Msg.GetId(), err)
	}

	pid, err := manager.Instance.CreateContainer(ctx, id, manager.ContainerConfig{
		Image:          req.Msg.GetImage(),
		ImageMetadata:  req.Msg.GetImageMetadata(),
		ReadonlyRootFs: req.Msg.GetReadonlyRootfs(),
		ContainerSpec:  req.Msg.GetContainerSpec(),
		Hostname:       req.Msg.GetHostname(),
		Process:        req.Msg.GetProcess(),
		UIDGidMapBase:  req.Msg.GetUidGidMapBase(),
		SerialNumber:   req.Msg.GetSerialNumber(),
		DNSNameservers: req.Msg.GetDnsNameservers(),
	})
	if err != nil {
		return nil, fmt.Errorf("creating container: %w", err)
	}

	return connect.NewResponse(&containermanager.CreateContainerResponse{Pid: uint32(pid)}), nil //nolint:gosec // Linux pids are positive and at most 2^22.
}

func (s *ContainerServiceServer) ModifyContainer(_ context.Context, req *connect.Request[containermanager.ModifyContainerRequest]) (*connect.Response[containermanager.ModifyContainerResponse], error) {
	id, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid container id %q: %w", req.Msg.GetId(), err)
	}

	err = manager.Instance.ModifyContainer(id, req.Msg.GetContainerSpec())
	if err != nil {
		return nil, fmt.Errorf("modifying container: %w", err)
	}

	return connect.NewResponse(&containermanager.ModifyContainerResponse{}), nil
}

func (s *ContainerServiceServer) StartContainer(ctx context.Context, req *connect.Request[containermanager.StartContainerRequest]) (*connect.Response[containermanager.StartContainerResponse], error) {
	mounts := make([]manager.VolumeMount, 0, len(req.Msg.GetMounts()))
	for _, mount := range req.Msg.GetMounts() {
		mounts = append(mounts, manager.VolumeMount{
			SourcePath:  mount.GetSourcePath(),
			Destination: mount.GetDestination(),
		})
	}

	id, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid container id %q: %w", req.Msg.GetId(), err)
	}

	err = manager.Instance.StartContainer(ctx, id, mounts)
	if err != nil {
		return nil, fmt.Errorf("starting container: %w", err)
	}

	return connect.NewResponse(&containermanager.StartContainerResponse{}), nil
}

func (s *ContainerServiceServer) StopContainer(_ context.Context, req *connect.Request[containermanager.StopContainerRequest]) (*connect.Response[containermanager.StopContainerResponse], error) {
	id, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid container id %q: %w", req.Msg.GetId(), err)
	}

	err = manager.Instance.StopContainer(id)
	if err != nil {
		return nil, fmt.Errorf("stopping container: %w", err)
	}

	return connect.NewResponse(&containermanager.StopContainerResponse{}), nil
}

func (s *ContainerServiceServer) RestartContainer(_ context.Context, req *connect.Request[containermanager.RestartContainerRequest]) (*connect.Response[containermanager.RestartContainerResponse], error) {
	id, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid container id %q: %w", req.Msg.GetId(), err)
	}

	err = manager.Instance.RestartContainer(id)
	if err != nil {
		return nil, fmt.Errorf("restarting container: %w", err)
	}

	return connect.NewResponse(&containermanager.RestartContainerResponse{}), nil
}

func (s *ContainerServiceServer) DeleteContainer(_ context.Context, req *connect.Request[containermanager.DeleteContainerRequest]) (*connect.Response[containermanager.DeleteContainerResponse], error) {
	id, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid container id %q: %w", req.Msg.GetId(), err)
	}

	err = manager.Instance.DeleteContainer(id)
	if err != nil {
		return nil, fmt.Errorf("deleting container: %w", err)
	}

	return connect.NewResponse(&containermanager.DeleteContainerResponse{}), nil
}

func (s *ContainerServiceServer) StartTerminalServer(ctx context.Context, req *connect.Request[containermanager.StartTerminalServerRequest]) (*connect.Response[containermanager.StartTerminalServerResponse], error) {
	containerID, err := uuid.Parse(req.Msg.ContainerId)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.ContainerId, err)
	}

	err = manager.Instance.StartTerminalServer(ctx, containerID)
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	return connect.NewResponse(&containermanager.StartTerminalServerResponse{}), nil
}

func (s *ContainerServiceServer) ListContainerStates(_ context.Context, _ *connect.Request[containermanager.ListContainerStatesRequest]) (*connect.Response[containermanager.ListContainerStatesResponse], error) {
	response := &containermanager.ListContainerStatesResponse{}

	for _, info := range manager.Instance.ListContainerStates() {
		state, err := mapContainerPowerState(info.State)
		if err != nil {
			return nil, err
		}

		response.States = append(response.States, &containermanager.ContainerStateEntry{
			Id:    info.ID.String(),
			State: state,
		})
	}

	return connect.NewResponse(response), nil
}

func mapContainerPowerState(state manager.ContainerPowerState) (containermanager.ContainerPowerState, error) {
	switch state {
	case manager.ContainerPowerUnknown:
		return containermanager.ContainerPowerState_CONTAINER_POWER_STATE_UNKNOWN, nil
	case manager.ContainerPowerStopped:
		return containermanager.ContainerPowerState_CONTAINER_POWER_STATE_STOPPED, nil
	case manager.ContainerPowerRunning:
		return containermanager.ContainerPowerState_CONTAINER_POWER_STATE_RUNNING, nil
	case manager.ContainerPowerPaused:
		return containermanager.ContainerPowerState_CONTAINER_POWER_STATE_PAUSED, nil
	default:
		return 0, fmt.Errorf("unknown container power state: %s", state)
	}
}
