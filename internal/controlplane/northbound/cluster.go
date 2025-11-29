package northbound

import (
	"beanstack/api/controlplane/northbound"
	"context"
)

type ClusterServiceServer struct {
	northbound.UnimplementedClusterServiceServer
}

func NewClusterServiceServer() *ClusterServiceServer {
	return &ClusterServiceServer{}
}

func (s *ClusterServiceServer) JoinNode(ctx context.Context, req *northbound.JoinNodeRequest) (*northbound.JoinNodeResponse, error) {
	return &northbound.JoinNodeResponse{}, nil
}
