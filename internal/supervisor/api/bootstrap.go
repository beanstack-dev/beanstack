package api

import (
	"beanstack/api/supervisor"
	"context"
)

type BootstrapServiceServer struct {
	supervisor.UnimplementedBootstrapServiceServer
}

func NewBootstrapServiceServer() *BootstrapServiceServer {
	return &BootstrapServiceServer{}
}

func (s *BootstrapServiceServer) BootstrapBeanstack(ctx context.Context, req *supervisor.BootstrapBeanstackRequest) (*supervisor.BootstrapBeanstackResponse, error) {
	return &supervisor.BootstrapBeanstackResponse{}, nil
}
