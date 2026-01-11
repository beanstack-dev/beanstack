package api

import (
	"beanstack/api/containermanager"
	"context"
)

type ContainerServiceServer struct {
	containermanager.UnimplementedContainerServiceServer
}

func NewContainerServiceServer() *ContainerServiceServer {
	return &ContainerServiceServer{}
}

func (s *ContainerServiceServer) ReconcileContainer(ctx context.Context, req *containermanager.ReconcileContainerRequest) (*containermanager.ReconcileContainerResponse, error) {
	return nil, nil
}
