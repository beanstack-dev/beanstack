package northbound

import (
	agent "beanstack/api/agent/management"
	"beanstack/api/controlplane/northbound"
	"beanstack/api/supervisor"
	"beanstack/api/types"
	"beanstack/internal/controlplane/config"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/tlsConfig"
	"context"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/The127/ioc"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

type ClusterServiceServer struct {
	northbound.UnimplementedClusterServiceServer
}

func NewClusterServiceServer() *ClusterServiceServer {
	return &ClusterServiceServer{}
}

func (s *ClusterServiceServer) JoinWorkerNode(ctx context.Context, req *northbound.JoinWorkerNodeRequest) (*northbound.JoinWorkerNodeResponse, error) {
	scope := ctx.Value("scope").(*ioc.DependencyProvider)
	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](scope)

	controlPlaneFingerprint := hex.EncodeToString(tlsConfigProvider.GetRootCertificateFingerprint())

	port := int32(4549)
	if req.NodePort != 0 {
		port = req.NodePort
	}

	joinEndpoint := fmt.Sprintf("%s:%d", req.NodeHost, port)

	var tlsCfg *tls.Config
	if req.NodeFingerprint == "" {
		tlsCfg = tlsConfigProvider.ClientConfigWithoutVerify("")
	} else {
		clientFingerprint, err := hex.DecodeString(req.NodeFingerprint)
		if err != nil {
			return nil, fmt.Errorf("decoding node fingerprint: %w", err)
		}

		tlsCfg = tlsConfigProvider.ClientConfigWithFingerprint("", clientFingerprint)
	}

	conn, err := grpc.NewClient(joinEndpoint, grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	bootstrapClient := supervisor.NewBootstrapServiceClient(conn)

	bootstrapBeanstackResponse, err := bootstrapClient.BootstrapBeanstack(ctx, &supervisor.BootstrapBeanstackRequest{
		ControlPlaneAddress:             config.C.Cluster.SouthboundAddress,
		ControlPlaneRootCertFingerprint: controlPlaneFingerprint,
		/*NodeConfig: &agent.NodeConfig{
			VxlanSourceAddress: "192.168.2.183", // TODO: set this
			VxlanPort:          4789,            // TODO set this
		},*/
	})
	if err != nil {
		return nil, fmt.Errorf("making node join cluster: %w", err)
	}

	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	nodeFilter := repositories.NewNodeFilter().
		WithMachineId(bootstrapBeanstackResponse.MachineId)

	node, err := dbContext.Nodes().FirstOrNil(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("checking if node exists: %w", err)
	}

	if node == nil {
		nodeCertFingerprint, err := hex.DecodeString(bootstrapBeanstackResponse.NodeRootCertFingerprint)
		if err != nil {
			return nil, fmt.Errorf("decoding node root cert fingerprint: %w", err)
		}

		node = repositories.NewNode(
			bootstrapBeanstackResponse.GetMachineId(),
			nodeCertFingerprint,
			req.NodeHost,
			int(bootstrapBeanstackResponse.MgmtPort),
			int(bootstrapBeanstackResponse.HealthPort),
			req.GetNodePool(),
			bootstrapBeanstackResponse.GetArch(),
			bootstrapBeanstackResponse.MachineSpec.GetCpuCores(),
			bootstrapBeanstackResponse.MachineSpec.GetRamBytes(),
			bootstrapBeanstackResponse.MachineSpec.GetDiskBytes(),
		)

		dbContext.Nodes().Insert(node)
		dbContext.JoinedNodes().Upsert(repositories.NewJoinedNode(node.GetId()))

		err = dbContext.SaveChanges(ctx)
		if err != nil {
			return nil, fmt.Errorf("saving changes: %w", err)
		}
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("node_id", node.GetId()))

	_, err = bootstrapClient.ConfirmBootstrap(ctx, &supervisor.ConfirmBootstrapRequest{})
	if err != nil {
		return nil, fmt.Errorf("confirming bootstrap: %w", err)
	}

	return &northbound.JoinWorkerNodeResponse{}, nil
}

func (s *ClusterServiceServer) ListNodePools(_ *northbound.ListNodePoolsRequest, stream northbound.ClusterService_ListNodePoolsServer) error {
	ctx := stream.Context()
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	nodePools, err := dbContext.Nodes().ListNodePools(ctx)
	if err != nil {
		return fmt.Errorf("getting node pools: %w", err)
	}

	for _, nodePool := range nodePools {
		err = stream.Send(&northbound.ListNodePoolsResponse{
			Name: nodePool,
		})
		if err != nil {
			return fmt.Errorf("sending node pool: %w", err)
		}
	}

	return nil
}

func (s *ClusterServiceServer) ListWorkerNodes(req *northbound.ListWorkerNodesRequest, stream northbound.ClusterService_ListWorkerNodesServer) error {
	ctx := stream.Context()
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	nodeFilter := repositories.NewNodeFilter()
	if req.NodePool != "" {
		nodeFilter = nodeFilter.WithNodePool(req.NodePool)
	}

	nodes, err := dbContext.Nodes().List(ctx, nodeFilter)
	if err != nil {
		return fmt.Errorf("getting nodes: %w", err)
	}

	for _, node := range nodes {
		err = stream.Send(&northbound.ListWorkerNodesResponse{
			NodeHost: node.GetAddress(),
			NodePool: node.GetNodePool(),
			Resources: &types.MachineSpec{
				CpuCores:  node.GetCpuCount(),
				RamBytes:  node.GetRamBytes(),
				DiskBytes: node.GetDiskBytes(),
			},
			Usage: &types.MachineSpec{
				CpuCores:  node.GetCpuCountReserved(),
				RamBytes:  node.GetRamBytesReserved(),
				DiskBytes: node.GetDiskBytesReserved(),
			},
			Arch:      node.GetArch(),
			NodeId:    node.GetId().String(),
			MachineId: node.GetMachineId(),
		})
		node.GetMachineId()

		if err != nil {
			return fmt.Errorf("sending node: %w", err)
		}
	}

	return nil
}

func (s *ClusterServiceServer) NodeHealthCheck(ctx context.Context, req *northbound.NodeHealthCheckRequest) (*northbound.NodeHealthCheckResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	nodeFilter := repositories.NewNodeFilter()

	nodeId, err := uuid.Parse(req.NodeId)
	if err != nil {
		nodeFilter.WithMachineId(req.NodeId)
	} else {
		nodeFilter.WithId(nodeId)
	}

	node, err := dbContext.Nodes().First(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("node_id", node.GetId()))

	response, err := http.Get(fmt.Sprintf("http://%s:%d/health", node.GetAddress(), node.GetHealthPort()))
	if err != nil {
		return nil, fmt.Errorf("making health check request: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer response.Body.Close()

	var healthResponse healthCheck.Response

	err = json.NewDecoder(response.Body).Decode(&healthResponse)
	if err != nil {
		return nil, fmt.Errorf("decoding health check response: %w", err)
	}

	services := make(map[string]*northbound.ServiceHealthResponse)

	for service, check := range healthResponse.Services {
		services[service] = &northbound.ServiceHealthResponse{
			Status: string(check.Status),
			Reason: check.Reason,
		}
	}

	return &northbound.NodeHealthCheckResponse{
		Status:   string(healthResponse.Status),
		Services: services,
	}, nil
}

func (s *ClusterServiceServer) ControlPlaneSql(ctx context.Context, req *northbound.ControlPlaneSqlRequest) (*northbound.ControlPlaneSqlResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	sqlResult, err := dbFactory.GetDatabase().RawSql(ctx, req.Query.Query)
	if err != nil {
		return nil, fmt.Errorf("executing sql query: %w", err)
	}

	return &northbound.ControlPlaneSqlResponse{
		Result: sqlResult,
	}, nil
}

func (s *ClusterServiceServer) NodeSql(ctx context.Context, req *northbound.NodeSqlRequest) (*northbound.NodeSqlResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	nodeFilter := repositories.NewNodeFilter()

	nodeId, err := uuid.Parse(req.NodeId)
	if err != nil {
		nodeFilter.WithMachineId(req.NodeId)
	} else {
		nodeFilter.WithId(nodeId)
	}

	node, err := dbContext.Nodes().First(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("node_id", node.GetId()))

	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](scope)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := grpc.NewClient(nodeEndpoint, grpc.WithTransportCredentials(credentials.NewTLS(tlsConfigProvider.ClientConfig(node.GetMachineId()))), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	agentClient := agent.NewNodeServiceClient(conn)

	response, err := agentClient.ExecSql(ctx, &agent.ExecSqlRequest{
		Query: req.Query,
	})
	if err != nil {
		return nil, fmt.Errorf("executing sql query: %w", err)
	}

	return &northbound.NodeSqlResponse{
		Result: response.Result,
	}, nil
}
