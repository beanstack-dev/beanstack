package api

import (
	microvm "beanstack/api/firecrackermanager"
	"context"
)

type FirecrackerServiceServer struct {
	microvm.UnimplementedFirecrackerServiceServer
}

func NewFirecrackerServiceServer() *FirecrackerServiceServer {
	return &FirecrackerServiceServer{}
}

func (s *FirecrackerServiceServer) ReconcileMicroVm(_ context.Context, req *microvm.ReconcileMicroVmRequest) (*microvm.ReconcileMicroVmResponse, error) {
	return &microvm.ReconcileMicroVmResponse{}, nil
}

func (s *FirecrackerServiceServer) StartTerminalServer(_ context.Context, req *microvm.StartTerminalServerRequest) (*microvm.StartTerminalServerResponse, error) {
	panic("implement me")

	return &microvm.StartTerminalServerResponse{}, nil
}
