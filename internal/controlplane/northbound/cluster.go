package northbound

import (
	agent "beanstack/api/agent/management"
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

	nodeAddress := fmt.Sprintf("%s:4545", req.NodeIp)
	conn, err := grpc.NewClient(nodeAddress, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}

	agentClient := agent.NewNodeServiceClient(conn)
	joinClusterResponse, err := agentClient.JoinCluster(ctx, &agent.JoinClusterRequest{
		ControlPlaneAddress: config.C.Cluster.SouthboundAddress,
	})
	if err != nil {
		return nil, fmt.Errorf("making node join cluster: %w", err)
	}

	dbFactory := ioc.GetDependency[db.Factory](scope)
	transaction, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting transaction: %w", err)
	}

	nodeFilter := repositories.NewNodeFilter().
		WithMachineId(joinClusterResponse.MachineId)
	node, err := transaction.Nodes().FirstOrNil(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("checking if node exists: %w", err)
	}

	if node != nil {
		node.SetCpuCount(joinClusterResponse.MachineSpec.GetCpuCores())
		node.SetRamBytes(joinClusterResponse.MachineSpec.GetRamBytes())
		node.SetDiskBytes(joinClusterResponse.MachineSpec.GetDiskBytes())

		err = transaction.Nodes().Update(ctx, node)
		if err != nil {
			return nil, fmt.Errorf("updating node: %w", err)
		}
	} else {
		node = repositories.NewNode(
			joinClusterResponse.GetMachineId(),
			nodeAddress,
			req.GetNodePool(),
			joinClusterResponse.GetArch(),
			joinClusterResponse.MachineSpec.GetCpuCores(),
			joinClusterResponse.MachineSpec.GetRamBytes(),
			joinClusterResponse.MachineSpec.GetDiskBytes(),
		)
		err = transaction.Nodes().Insert(ctx, node)
		if err != nil {
			return nil, fmt.Errorf("inserting node: %w", err)
		}
	}

	err = transaction.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return &northbound.JoinWorkerNodeResponse{}, nil
}
