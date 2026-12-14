package hub

import (
	"beanstack/api/agent/management/managementconnect"
	"beanstack/api/types"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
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
		ac.connectToNode(ctx, node)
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
	defer logging.CloseAndLog(ac.ctx, innerScope, "dependency scope")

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

	ac.connectToNode(ctx, node)

	return nil
}

func (ac *NodeConnectorImpl) Stop(_ context.Context) error {
	if ac.cancel != nil {
		ac.cancel()
	}

	return nil
}

func (ac *NodeConnectorImpl) getNodes(ctx context.Context) ([]*models.Node, error) {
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

func (ac *NodeConnectorImpl) getNode(ctx context.Context, nodeID uuid.UUID) (*models.Node, error) {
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

func (ac *NodeConnectorImpl) connectToNode(ctx context.Context, node *models.Node) {
	eventFanout := ioc.GetDependency[fanout.Fanout[*types.Event]](ac.dp)

	watcher := &nodeWatcher{
		logger: logging.FromContext(ctx).With("node_id", node.GetID()),
		stream: func(ctx context.Context, publish func(*types.Event)) error {
			return ac.streamEvents(ctx, node, publish)
		},
		publish:    eventFanout.Publish,
		wait:       waitFor,
		firstDelay: time.Second,
		maxDelay:   30 * time.Second,
	}

	go watcher.run(ctx)
}

func waitFor(ctx context.Context, delay time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(delay):
		return true
	}
}

func (ac *NodeConnectorImpl) streamEvents(ctx context.Context, node *models.Node, publish func(*types.Event)) error {
	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](ac.dp)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := network.NewConnectConn(nodeEndpoint, tlsConfigProvider.ClientConfig(node.GetMachineID()))
	if err != nil {
		return fmt.Errorf("creating client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	eventClient := managementconnect.NewEventServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	events := eventClient.Events(ctx)

	err = events.Send(nil)
	if err != nil {
		return fmt.Errorf("subscribing to events: %w", err)
	}

	for {
		event, err := events.Receive()
		if errors.Is(err, io.EOF) {
			return errors.New("the node closed the stream")
		}

		if err != nil {
			return fmt.Errorf("receiving event: %w", err)
		}

		logging.FromContext(ctx).Debugf("received event: %+v", event.Event)

		publish(event.Event)
	}
}
