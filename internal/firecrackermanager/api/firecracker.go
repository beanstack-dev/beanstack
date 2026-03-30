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

func (s *FirecrackerServiceServer) CreateMicroVm(_ context.Context, _ *microvm.CreateMicroVmRequest) (*microvm.CreateMicroVmResponse, error) {
	panic("implement me")
}

func (s *FirecrackerServiceServer) ModifyMicroVm(_ context.Context, _ *microvm.ModifyMicroVmRequest) (*microvm.ModifyMicroVmResponse, error) {
	panic("implement me")
}

func (s *FirecrackerServiceServer) DeleteMicroVm(_ context.Context, _ *microvm.DeleteMicroVmRequest) (*microvm.DeleteMicroVmResponse, error) {
	panic("implement me")
}

func (s *FirecrackerServiceServer) StartMicroVm(_ context.Context, _ *microvm.StartMicroVmRequest) (*microvm.StartMicroVmResponse, error) {
	panic("implement me")
}

func (s *FirecrackerServiceServer) StopMicroVm(_ context.Context, _ *microvm.StopMicroVmRequest) (*microvm.StopMicroVmResponse, error) {
	panic("implement me")
}

func (s *FirecrackerServiceServer) RestartMicroVm(_ context.Context, _ *microvm.RestartMicroVmRequest) (*microvm.RestartMicroVmResponse, error) {
	panic("implement me")
}

/*func (s *FirecrackerServiceServer) ReconcileMicroVm(_ context.Context, req *microvm.ReconcileMicroVmRequest) (*microvm.ReconcileMicroVmResponse, error) {
	size, _ := humanize.ParseBytes("5GB")

	networkAdapters := make([]manager.ReconcileMicroVmRequestNetworkAdapter, 0, len(req.Networks))
	for _, network := range req.Networks {
		addr, err := net.ParseMAC(network.MacAddress)
		if err != nil {
			return nil, fmt.Errorf("parsing mac address: %w", err)
		}
		networkAdapters = append(networkAdapters, manager.ReconcileMicroVmRequestNetworkAdapter{
			MacAddress:       addr,
			TapInterfaceName: network.AdapterName,
		})
	}

	err := manager.Instance.ScheduleMicroVm(manager.ReconcileMicroVmRequest{
		Id:              uuid.MustParse(req.Id),
		Kernel:          req.Kernel,
		Image:           req.Image,
		DiskBytes:       size,
		ReadonlyRootfs:  req.ReadonlyRootfs,
		NetworkAdapters: networkAdapters,
	})
	if err != nil {
		return nil, fmt.Errorf("scheduling reconciliation: %w", err)
	}

	return &microvm.ReconcileMicroVmResponse{}, nil
}*/

func (s *FirecrackerServiceServer) StartTerminalServer(_ context.Context, _ *microvm.StartTerminalServerRequest) (*microvm.StartTerminalServerResponse, error) {
	panic("implement me")

	return &microvm.StartTerminalServerResponse{}, nil
}
