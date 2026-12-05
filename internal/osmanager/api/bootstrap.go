package api

import (
	"beanstack/api/osmanager"
	"beanstack/internal/osmanager/config"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/tlsConfig"
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"strings"

	"github.com/The127/ioc"
	"gopkg.in/yaml.v3"
)

type BootstrapServiceServer struct {
	osmanager.UnimplementedBootstrapServiceServer
	nodeConfigPath string
}

func (s *BootstrapServiceServer) Bootstrap(ctx context.Context, req *osmanager.BootstrapRequest) (*osmanager.BootstrapResponse, error) {
	machineIdBytes, err := os.ReadFile("/etc/machine-id")
	if err != nil {
		return nil, fmt.Errorf("reading machine id: %w", err)
	}

	machineId := strings.TrimSpace(string(machineIdBytes))

	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](interceptors.GetScope(ctx))

	fingerprint := tlsConfigProvider.GetRootCertificateFingerprint()

	osConfig := config.OsConfig{
		RootCertificateFingerprint: req.RootCertFingerprint,
	}

	configFile, err := os.Create(s.nodeConfigPath)
	if err != nil {
		return nil, fmt.Errorf("failed to create node config file: %w", err)
	}
	defer logging.CloseAndLog(ctx, configFile, "node config file")

	err = yaml.NewEncoder(configFile).Encode(osConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to write node config: %w", err)
	}

	err = configFile.Close()
	if err != nil {
		return nil, fmt.Errorf("closing node config file: %w", err)
	}

	return &osmanager.BootstrapResponse{
		MachineId:               machineId,
		NodeRootCertFingerprint: hex.EncodeToString(fingerprint[:]),
	}, nil
}
