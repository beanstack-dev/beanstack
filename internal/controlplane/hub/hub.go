package hub

import "context"

type AgentConnector interface {
	Start(ctx context.Context) error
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

func (ac *AgentConnectorImpl) Stop() error {
	return nil
}
