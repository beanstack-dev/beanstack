package services

import (
	"beanstack/internal/controlplane/models"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"fmt"
)

type AgentConnector interface {
	Connect(node *models.Node) (*network.ConnectConn, error)
}

type tlsAgentConnector struct {
	tlsConfigProvider tlsConfig.Provider
}

func NewAgentConnector(tlsConfigProvider tlsConfig.Provider) AgentConnector {
	return &tlsAgentConnector{tlsConfigProvider: tlsConfigProvider}
}

func (c *tlsAgentConnector) Connect(node *models.Node) (*network.ConnectConn, error) {
	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := network.NewConnectConn(nodeEndpoint, c.tlsConfigProvider.ClientConfig(node.GetMachineID()))
	if err != nil {
		return nil, fmt.Errorf("creating client: %w", err)
	}

	return conn, nil
}
