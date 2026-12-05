package agentclient

import (
	"beanstack/api/agent/metadata"
	"beanstack/internal/metadata/config"
	"fmt"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Client struct {
	metadata.MetadataServiceClient

	conn *grpc.ClientConn
}

func Dial() (*Client, error) {
	conn, err := grpc.NewClient(config.C.AgentMetadataSocket, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, fmt.Errorf("creating agent grpc client: %w", err)
	}

	return &Client{
		MetadataServiceClient: metadata.NewMetadataServiceClient(conn),
		conn:                  conn,
	}, nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}
