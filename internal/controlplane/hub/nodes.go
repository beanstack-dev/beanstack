package hub

import (
	"beanstack/api/agent/management/managementconnect"
	"beanstack/api/types"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"codeberg.org/gwenya/go-fanout"
	"github.com/The127/ioc"
	"github.com/google/uuid"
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
	defer logging.CloseAndLog(context.Background(), innerScope, "dependency scope")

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

		err := ac.HandleNewNode(ac.ctx, joinedNode.GetID())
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

func (ac *NodeConnectorImpl) HandleNewNode(ctx context.Context, agentID uuid.UUID) error {
	node, err := ac.getNode(ctx, agentID)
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
	defer logging.CloseAndLog(ctx, innerScope, "dependency scope")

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

func (ac *NodeConnectorImpl) getNode(ctx context.Context, nodeID uuid.UUID) (*repositories.Node, error) {
	innerScope := ac.dp.NewScope()
	defer logging.CloseAndLog(ctx, innerScope, "dependency scope")

	dbFactory := ioc.GetDependency[db.Factory](innerScope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithID(nodeID))
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	return node, nil
}

func (ac *NodeConnectorImpl) connectToNode(ctx context.Context, node *repositories.Node) error {
	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](ac.dp)
	eventFanout := ioc.GetDependency[fanout.Fanout[*types.Event]](ac.dp)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := network.NewConnectConn(nodeEndpoint, tlsConfigProvider.ClientConfig(node.GetMachineID()))
	if err != nil {
		return fmt.Errorf("creating client: %w", err)
	}

	eventClient := managementconnect.NewEventServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	events := eventClient.Events(ctx)

	err = events.Send(nil)
	if err != nil {
		logging.CloseAndLog(ctx, conn, "agent connection")
		return fmt.Errorf("subscribing to events: %w", err)
	}

	go func() {
		defer logging.CloseAndLog(ctx, conn, "agent connection")

		for {
			event, err := events.Receive()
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
