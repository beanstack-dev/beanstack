package hub

import (
	"context"

	"github.com/google/uuid"
)

type AgentConnector interface {
	Start(ctx context.Context) error
	HandleNewAgent(agentId uuid.UUID) error
	Stop() error
}

type AgentConnectorImpl struct {
}

func NewAgentConnector() AgentConnector {
	return &AgentConnectorImpl{}
}

func (ac *AgentConnectorImpl) Start(ctx context.Context) error {
	return nil
}

func (ac *AgentConnectorImpl) HandleNewAgent(agentId uuid.UUID) error {
	return nil
}

func (ac *AgentConnectorImpl) Stop() error {
	return nil
}
