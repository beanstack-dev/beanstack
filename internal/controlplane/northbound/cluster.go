package northbound

import (
	"beanstack/api/agent"
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/controlplane/config"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"

	"github.com/The127/ioc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type ClusterServiceServer struct {
	northbound.UnimplementedClusterServiceServer
}

func NewClusterServiceServer() *ClusterServiceServer {
	return &ClusterServiceServer{}
}

func (s *ClusterServiceServer) JoinWorkerNode(ctx context.Context, req *northbound.JoinWorkerNodeRequest) (*northbound.JoinWorkerNodeResponse, error) {
	scope := ctx.Value("scope").(*ioc.DependencyProvider)

	conn, err := grpc.NewClient(fmt.Sprintf("%s:4545", req.NodeIp), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}

	agentClient := agent.NewNodeServiceClient(conn)
	_, err = agentClient.JoinCluster(ctx, &agent.JoinClusterRequest{
		ControlPlaneAddress: config.C.Cluster.SouthboundAddress,
	})
	if err != nil {
		return nil, fmt.Errorf("making node join cluster: %w", err)
	}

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
