package config

import (
	"fmt"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func Dial() (*grpc.ClientConn, error) {
	_, profile, err := NewManager().GetCurrentProfile()
	if err != nil {
		return nil, err
	}

	conn, err := grpc.NewClient(profile.Endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}

	return conn, nil
}
