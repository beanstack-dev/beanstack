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
	networks := make([]manager.NetworkAdapterInfo, 0, len(req.GetNetworks()))
	for _, adapter := range req.GetNetworks() {
		networks = append(networks, manager.NetworkAdapterInfo{
			AdapterName: adapter.GetAdapterName(),
			MacAddress:  adapter.GetMacAddress(),
			IpamMode:    adapter.GetIpamMode(),
		})
	}

	err := manager.Instance.CreateContainer(uuid.MustParse(req.GetId()), manager.ContainerConfig{
		Image:          req.GetImage(),
		ImageMetadata:  req.GetImageMetadata(),
		ReadonlyRootFs: req.GetReadonlyRootfs(),
		ContainerSpec:  req.GetContainerSpec(),
		Hostname:       req.GetHostname(),
		User:           req.GetUser(),
		Process:        req.GetProcess(),
		UidGidMapBase:  req.GetUidGidMapBase(),
		Networks:       networks,
		SerialNumber:   req.GetSerialNumber(),
	})
	if err != nil {
		return nil, fmt.Errorf("creating container: %w", err)
	}

	return &containermanager.CreateContainerResponse{}, nil
}

func (s *ContainerServiceServer) ModifyContainer(_ context.Context, req *containermanager.ModifyContainerRequest) (*containermanager.ModifyContainerResponse, error) {
	err := manager.Instance.ModifyContainer(uuid.MustParse(req.GetId()), req.GetContainerSpec())
	if err != nil {
		return nil, fmt.Errorf("modifying container: %w", err)
	}

	return &containermanager.ModifyContainerResponse{}, nil
}

func (s *ContainerServiceServer) StartContainer(_ context.Context, req *containermanager.StartContainerRequest) (*containermanager.StartContainerResponse, error) {
	err := manager.Instance.StartContainer(uuid.MustParse(req.GetId()))
	if err != nil {
		return nil, fmt.Errorf("starting container: %w", err)
	}

	return &containermanager.StartContainerResponse{}, nil
}

func (s *ContainerServiceServer) StopContainer(_ context.Context, req *containermanager.StopContainerRequest) (*containermanager.StopContainerResponse, error) {
	err := manager.Instance.StopContainer(uuid.MustParse(req.GetId()))
	if err != nil {
		return nil, fmt.Errorf("stopping container: %w", err)
	}

	return &containermanager.StopContainerResponse{}, nil
}

func (s *ContainerServiceServer) RestartContainer(_ context.Context, req *containermanager.RestartContainerRequest) (*containermanager.RestartContainerResponse, error) {
	err := manager.Instance.RestartContainer(uuid.MustParse(req.GetId()))
	if err != nil {
		return nil, fmt.Errorf("restarting container: %w", err)
	}

	return &containermanager.RestartContainerResponse{}, nil
}

func (s *ContainerServiceServer) DeleteContainer(_ context.Context, req *containermanager.DeleteContainerRequest) (*containermanager.DeleteContainerResponse, error) {
	err := manager.Instance.DeleteContainer(uuid.MustParse(req.GetId()))
	if err != nil {
		return nil, fmt.Errorf("deleting container: %w", err)
	}

	return &containermanager.DeleteContainerResponse{}, nil
}

func (s *ContainerServiceServer) StartTerminalServer(_ context.Context, req *containermanager.StartTerminalServerRequest) (*containermanager.StartTerminalServerResponse, error) {
	containerId := uuid.MustParse(req.ContainerId)

	err := manager.Instance.StartTerminalServer(containerId)
	if err != nil {
		return nil, fmt.Errorf("starting terminal server: %w", err)
	}

	return &containermanager.StartTerminalServerResponse{}, nil
}
