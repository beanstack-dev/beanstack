package api

import (
	proto "beanstack/api/agent"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

type NodeServiceServer struct {
	proto.UnimplementedNodeServiceServer
}

func NewNodeServiceServer() *NodeServiceServer {
	return &NodeServiceServer{}
}

func (s *NodeServiceServer) JoinCluster(ctx context.Context, req *proto.JoinClusterRequest) (*proto.JoinClusterResponse, error) {
	scope := ctx.Value("scope").(*ioc.DependencyProvider)

	tx, err := ioc.GetDependency[db.Factory](scope).GetTransaction(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting transaction: %w", err)
	}

	exists, err := tx.Cluster().Any(ctx, repositories.NewClusterFilter())
	if err != nil {
		return nil, fmt.Errorf("checking if cluster exists: %w", err)
	}

	if exists {
		return nil, fmt.Errorf("cluster already exists")
	}

	cluster := repositories.NewCluster(req.ControlPlaneAddress)
	err = tx.Cluster().Insert(ctx, cluster)
	if err != nil {
		return nil, fmt.Errorf("inserting cluster: %w", err)
	}

	return &proto.JoinClusterResponse{}, nil
}
