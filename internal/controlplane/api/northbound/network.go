package northbound

import (
	"beanstack/api/controlplane/northbound"
	"context"
)

type NetworkServiceServer struct {
	northbound.UnimplementedNetworkServiceServer
}

func NewNetworkServiceServer() *NetworkServiceServer {
	return &NetworkServiceServer{}
}

func (s *NetworkServiceServer) CreateNetwork(ctx context.Context, req *northbound.CreateNetworkRequest) (*northbound.CreateNetworkResponse, error) {
	return &northbound.CreateNetworkResponse{}, nil
}
