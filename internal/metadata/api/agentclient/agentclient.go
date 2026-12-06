package agentclient

import (
	"beanstack/api/agent/metadata/metadataconnect"
	"beanstack/internal/metadata/config"
	"beanstack/internal/utils/network"
	"fmt"
)

type Client struct {
	metadataconnect.MetadataServiceClient

	conn *network.ConnectConn
}

func Dial() (*Client, error) {
	conn, err := network.NewConnectConn(config.C.AgentMetadataSocket, nil)
	if err != nil {
		return nil, fmt.Errorf("creating agent client: %w", err)
	}

	return &Client{
		MetadataServiceClient: metadataconnect.NewMetadataServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options),
		conn:                  conn,
	}, nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}
