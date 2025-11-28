package api

import (
	proto "beanstack/api/agent"
	"context"
)

type NodeServiceServer struct {
	proto.UnimplementedNodeServiceServer
}

func NewNodeServiceServer() *NodeServiceServer {
	return &NodeServiceServer{}
}

func (s *NodeServiceServer) JoinCluster(ctx context.Context, req *proto.JoinClusterRequest) (*proto.JoinClusterResponse, error) {
	return &proto.JoinClusterResponse{}, nil
}

func (s *NodeServiceServer) UpdateCluster(ctx context.Context, req *proto.UpdateClusterRequest) (*proto.UpdateClusterResponse, error) {
	return &proto.UpdateClusterResponse{}, nil
}
