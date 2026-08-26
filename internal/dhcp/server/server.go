package server

import (
	agentdhcp "beanstack/api/agent/dhcp"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Server struct {
	agent agentdhcp.DhcpServiceClient
}

func Start(ctx context.Context, agentSocket string) error {
	conn, err := grpc.NewClient(agentSocket, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating agent grpc client: %w", err)
	}

	s := &Server{agent: agentdhcp.NewDhcpServiceClient(conn)}

	logging.FromContext(ctx).Infof("dhcp responder ready, agent api at %s", agentSocket)

	_ = s

	return nil
}
