package commands

import (
	agent "beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	"beanstack/api/supervisor"
	"beanstack/api/supervisor/supervisorconnect"
	"beanstack/api/types"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"context"
	"crypto/tls"
	"encoding/hex"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
)

type JoinWorkerNodeCommand struct {
	NodeHost        string
	NodePort        int32
	NodeFingerprint []byte
	NodePool        string
}

type JoinWorkerNodeResult struct{}

func HandleJoinWorkerNode(ctx context.Context, command JoinWorkerNodeCommand) (JoinWorkerNodeResult, error) {
	scope := interceptors.GetScope(ctx)
	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](scope)
	southbound := ioc.GetDependency[services.Southbound](scope)

	controlPlaneFingerprint := hex.EncodeToString(tlsConfigProvider.GetRootCertificateFingerprint())

	joinEndpoint := fmt.Sprintf("%s:%d", command.NodeHost, command.NodePort)

	var tlsCfg *tls.Config
	if command.NodeFingerprint == nil {
		tlsCfg = tlsConfigProvider.ClientConfigWithoutVerify("")
	} else {
		tlsCfg = tlsConfigProvider.ClientConfigWithFingerprint("", command.NodeFingerprint)
	}

	conn, err := network.NewConnectConn(joinEndpoint, tlsCfg)
	if err != nil {
		return JoinWorkerNodeResult{}, fmt.Errorf("creating client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "supervisor connection")

	bootstrapClient := supervisorconnect.NewBootstrapServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	bootstrapBeanstackResponse, err := bootstrapClient.BootstrapBeanstack(ctx, connect.NewRequest(&supervisor.BootstrapBeanstackRequest{
		ControlPlaneAddress:             southbound.Address,
		ControlPlaneRootCertFingerprint: controlPlaneFingerprint,
	}))
	if connect.CodeOf(err) == connect.CodeUnavailable {
		return JoinWorkerNodeResult{}, fmt.Errorf("making node %s join cluster: %w: %w", joinEndpoint, models.ErrNodeUnreachable, err)
	}

	if err != nil {
		return JoinWorkerNodeResult{}, fmt.Errorf("making node %s join cluster: %w", joinEndpoint, err)
	}

	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return JoinWorkerNodeResult{}, fmt.Errorf("creating db context: %w", err)
	}

	bootstrap := bootstrapBeanstackResponse.Msg

	node, err := dbContext.Nodes().FirstOrNil(ctx, repositories.NewNodeFilter().WithMachineID(bootstrap.GetMachineId()))
	if err != nil {
		return JoinWorkerNodeResult{}, fmt.Errorf("checking if node exists: %w", err)
	}

	if node == nil {
		nodeCertFingerprint, err := hex.DecodeString(bootstrap.GetNodeRootCertFingerprint())
		if err != nil {
			return JoinWorkerNodeResult{}, fmt.Errorf("decoding node root cert fingerprint: %w", err)
		}

		node = models.NewNode(
			bootstrap.GetMachineId(),
			nodeCertFingerprint,
			command.NodeHost,
			int(bootstrap.GetMgmtPort()),
			int(bootstrap.GetHealthPort()),
			command.NodePool,
			bootstrap.GetArch(),
			bootstrap.GetMachineSpec().GetCpuCores(),
			bootstrap.GetMachineSpec().GetRamBytes(),
			bootstrap.GetMachineSpec().GetDiskBytes(),
		)

		dbContext.Nodes().Insert(node)
		dbContext.JoinedNodes().Upsert(models.NewJoinedNode(node.GetID()))

		err = dbContext.SaveChanges(ctx)
		if err != nil {
			return JoinWorkerNodeResult{}, fmt.Errorf("saving changes: %w", err)
		}
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("node_id", node.GetID()))

	_, err = bootstrapClient.ConfirmBootstrap(ctx, connect.NewRequest(&supervisor.ConfirmBootstrapRequest{}))
	if err != nil {
		return JoinWorkerNodeResult{}, fmt.Errorf("confirming bootstrap: %w", err)
	}

	return JoinWorkerNodeResult{}, nil
}

type NodeSQLCommand struct {
	Node  string
	Query string
}

type NodeSQLResult struct {
	Result *types.SqlResult
}

func HandleNodeSQL(ctx context.Context, command NodeSQLCommand) (NodeSQLResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return NodeSQLResult{}, fmt.Errorf("creating db context: %w", err)
	}

	node, err := services.ResolveNode(ctx, dbContext, command.Node)
	if err != nil {
		return NodeSQLResult{}, err
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("node_id", node.GetID()))

	conn, err := agentConnection(scope, node)
	if err != nil {
		return NodeSQLResult{}, err
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	agentClient := managementconnect.NewNodeServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	response, err := agentClient.ExecSQL(ctx, connect.NewRequest(&agent.ExecSQLRequest{
		Query: &types.SqlQuery{Query: command.Query},
	}))
	if err != nil {
		return NodeSQLResult{}, fmt.Errorf("executing sql query: %w", err)
	}

	return NodeSQLResult{Result: response.Msg.GetResult()}, nil
}

type ControlPlaneSQLCommand struct {
	Query string
}

type ControlPlaneSQLResult struct {
	Result *types.SqlResult
}

func HandleControlPlaneSQL(ctx context.Context, command ControlPlaneSQLCommand) (ControlPlaneSQLResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	sqlResult, err := dbFactory.GetDatabase().RawSQL(ctx, command.Query)
	if err != nil {
		return ControlPlaneSQLResult{}, fmt.Errorf("executing sql query: %w", err)
	}

	return ControlPlaneSQLResult{Result: sqlResult}, nil
}
