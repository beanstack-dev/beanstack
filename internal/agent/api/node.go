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

	cluster, err := tx.Cluster().FirstOrNil(ctx, repositories.NewClusterFilter())
	if err != nil {
		return nil, fmt.Errorf("checking if cluster exists: %w", err)
	}

	if cluster == nil {
		cluster = repositories.NewCluster(req.ControlPlaneAddress)
		err = tx.Cluster().Insert(ctx, cluster)
		if err != nil {
			return nil, fmt.Errorf("inserting cluster: %w", err)
		}
	} else {
		cluster.SetAddress(req.ControlPlaneAddress)
		err = tx.Cluster().Update(ctx, cluster)
		if err != nil {
			return nil, fmt.Errorf("updating cluster: %w", err)
		}
	}

	return &proto.JoinClusterResponse{}, nil
}
