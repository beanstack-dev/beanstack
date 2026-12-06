package northbound

import (
	agent "beanstack/api/agent/management"
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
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

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

type ClusterServiceServer struct {
	northboundconnect.UnimplementedClusterServiceHandler
}

func NewClusterServiceServer() *ClusterServiceServer {
	return &ClusterServiceServer{}
}

func (s *ClusterServiceServer) JoinWorkerNode(ctx context.Context, req *connect.Request[northbound.JoinWorkerNodeRequest]) (*connect.Response[northbound.JoinWorkerNodeResponse], error) {
	scope := interceptors.GetScope(ctx)
	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](scope)

	controlPlaneFingerprint := hex.EncodeToString(tlsConfigProvider.GetRootCertificateFingerprint())

	port := int32(4549)
	if req.Msg.NodePort != 0 {
		port = req.Msg.NodePort
	}

	joinEndpoint := fmt.Sprintf("%s:%d", req.Msg.NodeHost, port)

	var tlsCfg *tls.Config
	if req.Msg.NodeFingerprint == "" {
		tlsCfg = tlsConfigProvider.ClientConfigWithoutVerify("")
	} else {
		clientFingerprint, err := hex.DecodeString(req.Msg.NodeFingerprint)
		if err != nil {
			return nil, fmt.Errorf("decoding node fingerprint: %w", err)
		}

		tlsCfg = tlsConfigProvider.ClientConfigWithFingerprint("", clientFingerprint)
	}

	conn, err := grpc.NewClient(joinEndpoint, grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "supervisor connection")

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
		WithMachineID(bootstrapBeanstackResponse.MachineId)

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
			nodeCertFingerprint, req.Msg.
				NodeHost, int(bootstrapBeanstackResponse.MgmtPort),
			int(bootstrapBeanstackResponse.HealthPort), req.Msg.
				GetNodePool(), bootstrapBeanstackResponse.GetArch(),
			bootstrapBeanstackResponse.MachineSpec.GetCpuCores(),
			bootstrapBeanstackResponse.MachineSpec.GetRamBytes(),
			bootstrapBeanstackResponse.MachineSpec.GetDiskBytes(),
		)

		dbContext.Nodes().Insert(node)
		dbContext.JoinedNodes().Upsert(repositories.NewJoinedNode(node.GetID()))

		err = dbContext.SaveChanges(ctx)
		if err != nil {
			return nil, fmt.Errorf("saving changes: %w", err)
		}
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("node_id", node.GetID()))

	_, err = bootstrapClient.ConfirmBootstrap(ctx, &supervisor.ConfirmBootstrapRequest{})
	if err != nil {
		return nil, fmt.Errorf("confirming bootstrap: %w", err)
	}

	return connect.NewResponse(&northbound.JoinWorkerNodeResponse{}), nil
}

func (s *ClusterServiceServer) ListNodePools(ctx context.Context, _ *connect.Request[northbound.ListNodePoolsRequest], stream *connect.ServerStream[northbound.ListNodePoolsResponse]) error {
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

func (s *ClusterServiceServer) ListWorkerNodes(ctx context.Context, req *connect.Request[northbound.ListWorkerNodesRequest], stream *connect.ServerStream[northbound.ListWorkerNodesResponse]) error {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	nodeFilter := repositories.NewNodeFilter()
	if req.Msg.NodePool != "" {
		nodeFilter = nodeFilter.WithNodePool(req.Msg.NodePool)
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
				CpuCores:  node.GetCPUCount(),
				RamBytes:  node.GetRAMBytes(),
				DiskBytes: node.GetDiskBytes(),
			},
			Usage: &types.MachineSpec{
				CpuCores:  node.GetCPUCountReserved(),
				RamBytes:  node.GetRAMBytesReserved(),
				DiskBytes: node.GetDiskBytesReserved(),
			},
			Arch:      node.GetArch(),
			NodeId:    node.GetID().String(),
			MachineId: node.GetMachineID(),
		})
		node.GetMachineID()

		if err != nil {
			return fmt.Errorf("sending node: %w", err)
		}
	}

	return nil
}

func (s *ClusterServiceServer) NodeHealthCheck(ctx context.Context, req *connect.Request[northbound.NodeHealthCheckRequest]) (*connect.Response[northbound.NodeHealthCheckResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	nodeFilter := repositories.NewNodeFilter()

	nodeID, err := uuid.Parse(req.Msg.NodeId)
	if err != nil {
		nodeFilter.WithMachineID(req.Msg.NodeId)
	} else {
		nodeFilter.WithID(nodeID)
	}

	node, err := dbContext.Nodes().First(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	response, err := http.Get(fmt.Sprintf("http://%s:%d/health", node.GetAddress(), node.GetHealthPort()))
	if err != nil {
		return nil, fmt.Errorf("making health check request: %w", err)
	}
	defer logging.CloseAndLog(ctx, response.Body, "health check response body")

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

	return connect.NewResponse(&northbound.NodeHealthCheckResponse{
		Status:   string(healthResponse.Status),
		Services: services,
	}), nil
}

func (s *ClusterServiceServer) ControlPlaneSQL(ctx context.Context, req *connect.Request[northbound.ControlPlaneSQLRequest]) (*connect.Response[northbound.ControlPlaneSQLResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	sqlResult, err := dbFactory.GetDatabase().RawSQL(ctx, req.Msg.Query.Query)
	if err != nil {
		return nil, fmt.Errorf("executing sql query: %w", err)
	}

	return connect.NewResponse(&northbound.ControlPlaneSQLResponse{
		Result: sqlResult,
	}), nil
}

func (s *ClusterServiceServer) NodeSQL(ctx context.Context, req *connect.Request[northbound.NodeSQLRequest]) (*connect.Response[northbound.NodeSQLResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	nodeFilter := repositories.NewNodeFilter()

	nodeID, err := uuid.Parse(req.Msg.NodeId)
	if err != nil {
		nodeFilter.WithMachineID(req.Msg.NodeId)
	} else {
		nodeFilter.WithID(nodeID)
	}

	node, err := dbContext.Nodes().First(ctx, nodeFilter)
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("node_id", node.GetID()))

	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](scope)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := grpc.NewClient(nodeEndpoint, grpc.WithTransportCredentials(credentials.NewTLS(tlsConfigProvider.ClientConfig(node.GetMachineID()))), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	agentClient := agent.NewNodeServiceClient(conn)

	response, err := agentClient.ExecSQL(ctx, &agent.ExecSQLRequest{
		Query: req.Msg.Query,
	})
	if err != nil {
		return nil, fmt.Errorf("executing sql query: %w", err)
	}

	return connect.NewResponse(&northbound.NodeSQLResponse{
		Result: response.Result,
	}), nil
}
