package api

import (
	"beanstack/api/containermanager"
	"beanstack/internal/containermanager/manager"
	"beanstack/internal/shared/types"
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

func (s *ContainerServiceServer) ReconcileContainer(_ context.Context, req *containermanager.ReconcileContainerRequest) (*containermanager.ReconcileContainerResponse, error) {
	err := manager.Instance.ScheduleContainer(manager.ReconcileContainerRequest{
		Id:             uuid.MustParse(req.GetId()),
		Image:          req.Image,
		ReadonlyRootFs: req.ReadonlyRootfs,
		State:          types.ContainerState(req.State),
		Hostname:       req.GetHostname(),
		User:           req.GetUser(),
		Process:        req.GetProcess(),
	})
	if err != nil {
		return nil, fmt.Errorf("scheduling reconciliation: %w", err)
	}

	return &containermanager.ReconcileContainerResponse{}, nil
}
