package api

import (
	microvm "beanstack/api/firecrackermanager"
	"beanstack/internal/firecrackermanager/manager"
	"context"
	"fmt"

	"github.com/dustin/go-humanize"
	"github.com/google/uuid"
)

type FirecrackerServiceServer struct {
	microvm.UnimplementedFirecrackerServiceServer
}

func NewFirecrackerServiceServer() *FirecrackerServiceServer {
	return &FirecrackerServiceServer{}
}

func (s *FirecrackerServiceServer) ReconcileMicroVm(_ context.Context, req *microvm.ReconcileMicroVmRequest) (*microvm.ReconcileMicroVmResponse, error) {
	size, _ := humanize.ParseBytes("5GB")

	err := manager.Instance.ScheduleMicroVm(manager.ReconcileMicroVmRequest{
		Id:             uuid.MustParse(req.Id),
		Kernel:         req.Kernel,
		Image:          req.Image,
		DiskBytes:      size,
		ReadonlyRootfs: req.ReadonlyRootfs,
	})
	if err != nil {
		return nil, fmt.Errorf("scheduling reconciliation: %w", err)
	}

	return &microvm.ReconcileMicroVmResponse{}, nil
}

func (s *FirecrackerServiceServer) StartTerminalServer(_ context.Context, req *microvm.StartTerminalServerRequest) (*microvm.StartTerminalServerResponse, error) {
	panic("implement me")

	return &microvm.StartTerminalServerResponse{}, nil
}
