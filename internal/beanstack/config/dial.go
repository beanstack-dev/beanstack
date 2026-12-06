package config

import (
	"beanstack/api/clientretry"
	"beanstack/internal/utils/network"
	"fmt"
)

func Dial() (*network.ConnectConn, error) {
	_, profile, err := NewManager().GetCurrentProfile()
	if err != nil {
		return nil, err
	}

	conn, err := network.NewConnectConn(profile.Endpoint, nil, clientretry.AbortedConnectInterceptor())
	if err != nil {
		return nil, fmt.Errorf("creating client: %w", err)
	}

	return conn, nil
}
