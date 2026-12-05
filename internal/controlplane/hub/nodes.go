package hub

import (
	agent "beanstack/api/agent/management"
	"beanstack/api/types"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/tlsConfig"
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"codeberg.org/gwenya/go-fanout"
	"github.com/The127/ioc"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

type NodeConnector interface {
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}

type NodeConnectorImpl struct {
	dp     *ioc.DependencyProvider
	ctx    context.Context
	cancel context.CancelFunc
}

func NewNodeConnector(dp *ioc.DependencyProvider) NodeConnector {
	return &NodeConnectorImpl{
		dp: dp,
	}
}

func (ac *NodeConnectorImpl) Start(ctx context.Context) error {
	ac.ctx, ac.cancel = context.WithCancel(ctx)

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

	go ac.joinedNodesPickerUpper()

	return nil
}

func (ac *NodeConnectorImpl) joinedNodesPickerUpper() {
	for {
		select {
		case <-ac.ctx.Done():
			return
		case <-time.After(time.Second * 5):
			ac.pickUpJoinedNodes()
		}
	}
}

func (ac *NodeConnectorImpl) pickUpJoinedNodes() {
	innerScope := ac.dp.NewScope()
	//goland:noinspection GoUnhandledErrorResult
	defer innerScope.Close()

	dbFactory := ioc.GetDependency[db.Factory](innerScope)

	dbContext, err := dbFactory.NewContext(ac.ctx)
	if err != nil {
		logging.Logger.Errorf("creating db context: %s", err)
		return
	}

	joinedNodes, err := dbContext.JoinedNodes().List(ac.ctx)
	if err != nil {
		logging.Logger.Errorf("listing joined nodes: %s", err)
		return
	}

	if len(joinedNodes) == 0 {
		return
	}

	for _, joinedNode := range joinedNodes {
		if joinedNode == nil {
			continue
		}

		err := ac.HandleNewNode(ac.ctx, joinedNode.GetId())
		if err != nil {
			logging.Logger.Errorf("handling new node: %s", err)
			return
		}

		dbContext.JoinedNodes().Delete(joinedNode)
	}

	err = dbContext.SaveChanges(ac.ctx)
	if err != nil {
		logging.Logger.Errorf("saving changes: %s", err)
		return
	}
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

func (ac *NodeConnectorImpl) Stop(_ context.Context) error {
	if ac.cancel != nil {
		ac.cancel()
	}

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
	eventFanout := ioc.GetDependency[fanout.Fanout[*types.Event]](ac.dp)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := grpc.NewClient(nodeEndpoint, grpc.WithTransportCredentials(credentials.NewTLS(tlsConfigProvider.ClientConfig(node.GetMachineId()))), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}

	eventClient := agent.NewEventServiceClient(conn)

	events, err := eventClient.Events(ctx)
	if err != nil {
		//goland:noinspection GoUnhandledErrorResult
		conn.Close()
		return fmt.Errorf("subscribing to events: %w", err)
	}

	go func() {
		//goland:noinspection GoUnhandledErrorResult
		defer conn.Close()

		for {
			event, err := events.Recv()
			if err != nil {
				if !errors.Is(err, io.EOF) {
					logging.FromContext(ctx).Errorf("error receiving event: %s", err)
				}

				return
			}

			logging.FromContext(ctx).Debugf("received event: %+v", event.Event)

			eventFanout.Publish(event.Event)
		}
	}()

	return nil
}
