package api

import (
	"beanstack/api/osmanager"
	"beanstack/api/osmanager/osmanagerconnect"
	"beanstack/internal/osmanager/config"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/tlsConfig"
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"strings"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"gopkg.in/yaml.v3"
)

type BootstrapServiceServer struct {
	osmanagerconnect.UnimplementedBootstrapServiceHandler

	nodeConfigPath string
}

func (s *BootstrapServiceServer) Bootstrap(ctx context.Context, req *connect.Request[osmanager.BootstrapRequest]) (*connect.Response[osmanager.BootstrapResponse], error) {
	machineIDBytes, err := os.ReadFile("/etc/machine-id")
	if err != nil {
		return nil, fmt.Errorf("reading machine id: %w", err)
	}

	machineID := strings.TrimSpace(string(machineIDBytes))

	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](interceptors.GetScope(ctx))

	fingerprint := tlsConfigProvider.GetRootCertificateFingerprint()

	osConfig := config.OsConfig{
		RootCertificateFingerprint: req.Msg.RootCertFingerprint,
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

	return connect.NewResponse(&osmanager.BootstrapResponse{
		MachineId:               machineID,
		NodeRootCertFingerprint: hex.EncodeToString(fingerprint[:]),
	}), nil
}
