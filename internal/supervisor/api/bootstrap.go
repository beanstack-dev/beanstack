package api

import (
	"beanstack/api/supervisor"
	"beanstack/internal/shared/node"
	"beanstack/internal/supervisor/config"
	"context"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type BootstrapServiceServer struct {
	supervisor.UnimplementedBootstrapServiceServer
	bootstrapDone chan struct{}
}

func NewBootstrapServiceServer(bootstrapDone chan struct{}) *BootstrapServiceServer {
	return &BootstrapServiceServer{
		bootstrapDone: bootstrapDone,
	}
}

func (s *BootstrapServiceServer) BootstrapBeanstack(ctx context.Context, req *supervisor.BootstrapBeanstackRequest) (*supervisor.BootstrapBeanstackResponse, error) {
	nodeConfig := node.Config{
		ControlPlaneAddress:     req.ControlPlaneAddress,
		ControlPlaneFingerprint: req.ControlPlaneRootCertFingerprint,
	}

	configFile, err := os.Create(config.C.NodeConfigPath)
	if err != nil {
		return nil, fmt.Errorf("failed to create node config file: %w", err)
	}
	defer configFile.Close()

	err = yaml.NewEncoder(configFile).Encode(nodeConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to write node config file: %w", err)
	}

	close(s.bootstrapDone)

	return &supervisor.BootstrapBeanstackResponse{}, nil
}
