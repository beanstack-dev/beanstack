package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

type ClusterServiceServer struct {
	northbound.UnimplementedClusterServiceServer
}

func NewClusterServiceServer() *ClusterServiceServer {
	return &ClusterServiceServer{}
}

func (s *ClusterServiceServer) JoinWorkerNode(ctx context.Context, req *northbound.JoinWorkerNodeRequest) (*northbound.JoinWorkerNodeResponse, error) {
	scope := ctx.Value("scope").(*ioc.DependencyProvider)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	transaction, err := dbFactory.GetTransaction(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting transaction: %w", err)
	}

	node := repositories.NewNode()
	err = transaction.Nodes().Insert(ctx, node)
	if err != nil {
		return nil, fmt.Errorf("inserting node: %w", err)
	}

	return &northbound.JoinWorkerNodeResponse{}, nil
}
