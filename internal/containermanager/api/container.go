package api

import (
	"beanstack/api/containermanager"
	"beanstack/internal/containermanager/manager"
	"context"
	"fmt"

	"github.com/google/uuid"
)

type ContainerServiceServer struct {
	containermanager.UnimplementedContainerServiceServer
}

func NewContainerServiceServer() *ContainerServiceServer {
	return &ContainerServiceServer{}
}

func (s *ContainerServiceServer) CreateContainer(_ context.Context, req *containermanager.CreateContainerRequest) (*containermanager.CreateContainerResponse, error) {
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid container id %q: %w", req.GetId(), err)
	}

	pid, err := manager.Instance.CreateContainer(id, manager.ContainerConfig{
		Image:          req.GetImage(),
		ImageMetadata:  req.GetImageMetadata(),
		ReadonlyRootFs: req.GetReadonlyRootfs(),
		ContainerSpec:  req.GetContainerSpec(),
		Hostname:       req.GetHostname(),
		Process:        req.GetProcess(),
		UidGidMapBase:  req.GetUidGidMapBase(),
		SerialNumber:   req.GetSerialNumber(),
		DnsNameservers: req.GetDnsNameservers(),
	})
	if err != nil {
		return nil, fmt.Errorf("creating container: %w", err)
	}

	return &containermanager.CreateContainerResponse{Pid: uint32(pid)}, nil //nolint:gosec // Linux pids are positive and at most 2^22.
}

func (s *ContainerServiceServer) ModifyContainer(_ context.Context, req *containermanager.ModifyContainerRequest) (*containermanager.ModifyContainerResponse, error) {
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid container id %q: %w", req.GetId(), err)
	}

	err = manager.Instance.ModifyContainer(id, req.GetContainerSpec())
	if err != nil {
		return nil, fmt.Errorf("modifying container: %w", err)
	}

	return &containermanager.ModifyContainerResponse{}, nil
}

func (s *ContainerServiceServer) StartContainer(_ context.Context, req *containermanager.StartContainerRequest) (*containermanager.StartContainerResponse, error) {
	mounts := make([]manager.VolumeMount, 0, len(req.GetMounts()))
	for _, mount := range req.GetMounts() {
		mounts = append(mounts, manager.VolumeMount{
			SourcePath:  mount.GetSourcePath(),
			Destination: mount.GetDestination(),
		})
	}

	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid container id %q: %w", req.GetId(), err)
	}

	err = manager.Instance.StartContainer(id, mounts)
	if err != nil {
		return nil, fmt.Errorf("starting container: %w", err)
	}

	return &containermanager.StartContainerResponse{}, nil
}

func (s *ContainerServiceServer) StopContainer(_ context.Context, req *containermanager.StopContainerRequest) (*containermanager.StopContainerResponse, error) {
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid container id %q: %w", req.GetId(), err)
	}

	err = manager.Instance.StopContainer(id)
	if err != nil {
		return nil, fmt.Errorf("stopping container: %w", err)
	}

	return &containermanager.StopContainerResponse{}, nil
}

func (s *ContainerServiceServer) RestartContainer(_ context.Context, req *containermanager.RestartContainerRequest) (*containermanager.RestartContainerResponse, error) {
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid container id %q: %w", req.GetId(), err)
	}

	err = manager.Instance.RestartContainer(id)
	if err != nil {
		return nil, fmt.Errorf("restarting container: %w", err)
	}

	return &containermanager.RestartContainerResponse{}, nil
}

func (s *ContainerServiceServer) DeleteContainer(_ context.Context, req *containermanager.DeleteContainerRequest) (*containermanager.DeleteContainerResponse, error) {
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid container id %q: %w", req.GetId(), err)
	}

	err = manager.Instance.DeleteContainer(id)
	if err != nil {
		return nil, fmt.Errorf("deleting container: %w", err)
	}

	return &containermanager.DeleteContainerResponse{}, nil
}

func (s *ContainerServiceServer) StartTerminalServer(_ context.Context, req *containermanager.StartTerminalServerRequest) (*containermanager.StartTerminalServerResponse, error) {
	containerId, err := uuid.Parse(req.ContainerId)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.ContainerId, err)
	}

	err = manager.Instance.StartTerminalServer(containerId)
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	return &containermanager.StartTerminalServerResponse{}, nil
}

func (s *ContainerServiceServer) ListContainerStates(_ context.Context, _ *containermanager.ListContainerStatesRequest) (*containermanager.ListContainerStatesResponse, error) {
	response := &containermanager.ListContainerStatesResponse{}

	for _, info := range manager.Instance.ListContainerStates() {
		state, err := mapContainerPowerState(info.State)
		if err != nil {
			return nil, err
		}

		response.States = append(response.States, &containermanager.ContainerStateEntry{
			Id:    info.Id.String(),
			State: state,
		})
	}

	return response, nil
}

func mapContainerPowerState(state manager.ContainerPowerState) (containermanager.ContainerPowerState, error) {
	switch state {
	case manager.ContainerPowerUnknown:
		return containermanager.ContainerPowerState_Unknown, nil
	case manager.ContainerPowerStopped:
		return containermanager.ContainerPowerState_Stopped, nil
	case manager.ContainerPowerRunning:
		return containermanager.ContainerPowerState_Running, nil
	case manager.ContainerPowerPaused:
		return containermanager.ContainerPowerState_Paused, nil
	default:
		return 0, fmt.Errorf("unknown container power state: %s", state)
	}
}
