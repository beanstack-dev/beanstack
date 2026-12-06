package api

import (
	"beanstack/api/supervisor"
	"beanstack/api/supervisor/supervisorconnect"
	"beanstack/api/types"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/node"
	"beanstack/internal/shared/tlsConfig"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"syscall"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"golang.org/x/sys/unix"
	"gopkg.in/yaml.v3"
)

type Settings struct {
	NodeConfigPath     string
	MgmtEndpointPort   int
	HealthEndpointPort int
}

type BootstrapServiceServer struct {
	supervisorconnect.UnimplementedBootstrapServiceHandler

	settings      Settings
	bootstrapDone chan struct{}
}

func NewBootstrapServiceServer(settings Settings, bootstrapDone chan struct{}) *BootstrapServiceServer {
	return &BootstrapServiceServer{
		settings:      settings,
		bootstrapDone: bootstrapDone,
	}
}

func (s *BootstrapServiceServer) ConfirmBootstrap(_ context.Context, _ *connect.Request[supervisor.ConfirmBootstrapRequest]) (*connect.Response[supervisor.ConfirmBootstrapResponse], error) {
	err := os.Rename(s.settings.NodeConfigPath+".tmp", s.settings.NodeConfigPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("bootstrap not started, call BootstrapBeanstack first")
		}

		return nil, fmt.Errorf("renaming node config file: %w", err)
	}

	close(s.bootstrapDone)

	return connect.NewResponse(&supervisor.ConfirmBootstrapResponse{}), nil
}

func (s *BootstrapServiceServer) BootstrapBeanstack(ctx context.Context, req *connect.Request[supervisor.BootstrapBeanstackRequest]) (*connect.Response[supervisor.BootstrapBeanstackResponse], error) {
	machineIDBytes, err := os.ReadFile("/etc/machine-id")
	if err != nil {
		return nil, fmt.Errorf("reading machine id: %w", err)
	}

	machineID := strings.TrimSpace(string(machineIDBytes))

	mi := &syscall.Sysinfo_t{}

	err = syscall.Sysinfo(mi)
	if err != nil {
		return nil, fmt.Errorf("getting ram: %w", err)
	}

	ramBytes := mi.Totalram * uint64(mi.Unit)

	var st syscall.Statfs_t

	err = syscall.Statfs("/var/lib/beanstack", &st)
	if err != nil {
		return nil, fmt.Errorf("getting disk: %w", err)
	}

	diskBytes := st.Blocks * uint64(st.Bsize) //nolint:gosec // Block sizes are positive.

	var utsname unix.Utsname

	err = unix.Uname(&utsname)
	if err != nil {
		return nil, fmt.Errorf("getting arch: %w", err)
	}

	arch := unix.ByteSliceToString(utsname.Machine[:])

	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](interceptors.GetScope(ctx))

	fingerprint := tlsConfigProvider.GetRootCertificateFingerprint()

	// write the config file
	nodeConfig := node.Config{
		ControlPlaneAddress:     req.Msg.ControlPlaneAddress,
		ControlPlaneFingerprint: req.Msg.ControlPlaneRootCertFingerprint,
	}

	configFile, err := os.Create(s.settings.NodeConfigPath + ".tmp")
	if err != nil {
		return nil, fmt.Errorf("failed to create node config file: %w", err)
	}
	defer logging.CloseAndLog(ctx, configFile, "node config file")

	err = yaml.NewEncoder(configFile).Encode(nodeConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to write node config file: %w", err)
	}

	err = configFile.Close()
	if err != nil {
		return nil, fmt.Errorf("closing node config file: %w", err)
	}

	// respond
	return connect.NewResponse(&supervisor.BootstrapBeanstackResponse{
		NodeRootCertFingerprint: hex.EncodeToString(fingerprint[:]),
		MachineId:               machineID,
		Arch:                    arch,
		MachineSpec: &types.MachineSpec{
			CpuCores:  uint32(runtime.NumCPU()), //nolint:gosec // Cpu counts fit in 32 bits.
			RamBytes:  ramBytes,
			DiskBytes: diskBytes,
		},
		MgmtPort:   int32(s.settings.MgmtEndpointPort),   //nolint:gosec // Config load refuses ports outside 1 to 65535.
		HealthPort: int32(s.settings.HealthEndpointPort), //nolint:gosec // Config load refuses ports outside 1 to 65535.
	}), nil
}
