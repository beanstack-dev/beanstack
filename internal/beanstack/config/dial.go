package config

import (
	"beanstack/api/clientretry"
	"fmt"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func Dial() (*grpc.ClientConn, error) {
	_, profile, err := NewManager().GetCurrentProfile()
	if err != nil {
		return nil, err
	}

	conn, err := grpc.NewClient(
		profile.Endpoint,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(clientretry.AbortedInterceptor()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}

	return conn, nil
}
