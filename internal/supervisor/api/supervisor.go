package api

import (
	"beanstack/api/supervisor"
	"context"
)

type SupervisorServiceServer struct {
	supervisor.UnimplementedSupervisorServiceServer
}

func NewSupervisorServiceServer() *SupervisorServiceServer {
	return &SupervisorServiceServer{}
}

func (s *SupervisorServiceServer) Dummy(ctx context.Context, req *supervisor.Foo) (*supervisor.Foo, error) {
	return &supervisor.Foo{}, nil
}
