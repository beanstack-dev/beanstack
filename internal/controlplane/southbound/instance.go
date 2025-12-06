package southbound

import (
	"beanstack/api/controlplane/southbound"
	"context"
)

type InstanceServiceServer struct {
	southbound.UnimplementedInstanceServiceServer
}

func NewInstanceServiceServer() *InstanceServiceServer {
	return &InstanceServiceServer{}
}

func (s *InstanceServiceServer) NotifyInstanceDeleted(ctx context.Context, req *southbound.NotifyInstanceDeletedRequest) (*southbound.NotifyInstanceDeletedResponse, error) {
	return &southbound.NotifyInstanceDeletedResponse{}, nil
}
