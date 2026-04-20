package hub

import (
	agent "beanstack/api/agent/management"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/tlsConfig"
	"context"
	"fmt"

	"github.com/The127/ioc"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

type NodeConnector interface {
	Start(ctx context.Context) error
	HandleNewNode(ctx context.Context, agentId uuid.UUID) error
	Stop(ctx context.Context) error
}

type NodeConnectorImpl struct {
	dp *ioc.DependencyProvider
}

func NewNodeConnector(dp *ioc.DependencyProvider) NodeConnector {
	return &NodeConnectorImpl{
		dp: dp,
	}
}

func (ac *NodeConnectorImpl) Start(ctx context.Context) error {
	node, err := ac.getNodes(ctx)
	if err != nil {
		return fmt.Errorf("getting nodes: %w", err)
	}

	for _, node := range node {
		err := ac.connectToNode(ctx, node)
		if err != nil {
			return fmt.Errorf("connecting to node: %w", err)
		}
	}

	return nil
}

func (ac *NodeConnectorImpl) HandleNewNode(ctx context.Context, agentId uuid.UUID) error {
	node, err := ac.getNode(ctx, agentId)
	if err != nil {
		return fmt.Errorf("getting node: %w", err)
	}

	err = ac.connectToNode(ctx, node)
	if err != nil {
		return fmt.Errorf("connecting to node: %w", err)
	}

	return nil
}

func (ac *NodeConnectorImpl) Stop(ctx context.Context) error {
	return nil
}

func (ac *NodeConnectorImpl) getNodes(ctx context.Context) ([]*repositories.Node, error) {
	innerScope := ac.dp.NewScope()
	//goland:noinspection GoUnhandledErrorResult
	defer innerScope.Close()

	dbFactory := ioc.GetDependency[db.Factory](innerScope)
	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	nodes, err := dbContext.Nodes().List(ctx, repositories.NewNodeFilter())
	if err != nil {
		return nil, fmt.Errorf("getting agents: %w", err)
	}

	return nodes, nil
}

func (ac *NodeConnectorImpl) getNode(ctx context.Context, nodeId uuid.UUID) (*repositories.Node, error) {
	innerScope := ac.dp.NewScope()
	//goland:noinspection GoUnhandledErrorResult
	defer innerScope.Close()

	dbFactory := ioc.GetDependency[db.Factory](innerScope)
	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithId(nodeId))
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	return node, nil
}

func (ac *NodeConnectorImpl) connectToNode(ctx context.Context, node *repositories.Node) error {
	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](ac.dp)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())
	conn, err := grpc.NewClient(nodeEndpoint, grpc.WithTransportCredentials(credentials.NewTLS(tlsConfigProvider.ClientConfig(node.GetMachineId()))))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}

	eventClient := agent.NewEventServiceClient(conn)
	events, err := eventClient.Events(ctx)
	if err != nil {
		return fmt.Errorf("subscribing to events: %w", err)
	}

	go func() {
		// TODO: actual handling of events
		for {
			_, err := events.Recv()
			if err != nil {
				logging.Logger.Errorf("error receiving event: %s", err)
				return
			}
		}
	}()

	return nil
}
