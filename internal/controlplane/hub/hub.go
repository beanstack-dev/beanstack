package hub

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"

	"github.com/The127/ioc"
	"github.com/google/uuid"
)

type AgentConnector interface {
	Start(ctx context.Context) error
	HandleNewAgent(ctx context.Context, agentId uuid.UUID) error
	Stop(ctx context.Context) error
}

type AgentConnectorImpl struct {
	dp *ioc.DependencyProvider
}

func NewAgentConnector(dp *ioc.DependencyProvider) AgentConnector {
	return &AgentConnectorImpl{
		dp: dp,
	}
}

func (ac *AgentConnectorImpl) Start(ctx context.Context) error {
	agents, err := ac.getAgents(ctx)
	if err != nil {
		return fmt.Errorf("getting agents: %w", err)
	}

	for _, agent := range agents {
		err := ac.connectToAgent(ctx, agent)
		if err != nil {
			return fmt.Errorf("connecting to agent: %w", err)
		}
	}

	return nil
}

func (ac *AgentConnectorImpl) HandleNewAgent(ctx context.Context, agentId uuid.UUID) error {
	agent, err := ac.getAgent(ctx, agentId)
	if err != nil {
		return fmt.Errorf("getting agent: %w", err)
	}

	err = ac.connectToAgent(ctx, agent)
	if err != nil {
		return fmt.Errorf("connecting to agent: %w", err)
	}

	return nil
}

func (ac *AgentConnectorImpl) Stop(ctx context.Context) error {
	return nil
}

func (ac *AgentConnectorImpl) getAgents(ctx context.Context) ([]*repositories.Node, error) {
	innerScope := ac.dp.NewScope()
	//goland:noinspection GoUnhandledErrorResult
	defer innerScope.Close()

	dbFactory := ioc.GetDependency[db.Factory](innerScope)
	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	agents, err := dbContext.Nodes().List(ctx, repositories.NewNodeFilter())
	if err != nil {
		return nil, fmt.Errorf("getting agents: %w", err)
	}

	return agents, nil
}

func (ac *AgentConnectorImpl) getAgent(ctx context.Context, agentId uuid.UUID) (*repositories.Node, error) {
	innerScope := ac.dp.NewScope()
	//goland:noinspection GoUnhandledErrorResult
	defer innerScope.Close()

	dbFactory := ioc.GetDependency[db.Factory](innerScope)
	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	agent, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithId(agentId))
	if err != nil {
		return nil, fmt.Errorf("getting agent: %w", err)
	}

	return agent, nil
}

func (ac *AgentConnectorImpl) connectToAgent(ctx context.Context, agent *repositories.Node) error {
	return nil
}
