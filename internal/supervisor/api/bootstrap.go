package api

import (
	"beanstack/api/supervisor"
	"beanstack/api/types"
	"beanstack/internal/shared/node"
	"beanstack/internal/supervisor/config"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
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

func (s *BootstrapServiceServer) ConfirmBootstrap(ctx context.Context, req *supervisor.ConfirmBootstrapRequest) (*supervisor.ConfirmBootstrapResponse, error) {
	err := os.Rename(config.C.NodeConfigPath+".tmp", config.C.NodeConfigPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("bootstrap not started, call BootstrapBeanstack first")
		}

		return nil, fmt.Errorf("renaming node config file: %w", err)
	}

	close(s.bootstrapDone)
	return &supervisor.ConfirmBootstrapResponse{}, nil
}

func (s *BootstrapServiceServer) BootstrapBeanstack(ctx context.Context, req *supervisor.BootstrapBeanstackRequest) (*supervisor.BootstrapBeanstackResponse, error) {
	machineIdBytes, err := os.ReadFile("/etc/machine-id")
	if err != nil {
		return nil, fmt.Errorf("reading machine id: %w", err)
	}

	machineId := strings.TrimSpace(string(machineIdBytes))

	mi := &syscall.Sysinfo_t{}
	err = syscall.Sysinfo(mi)
	if err != nil {
		return nil, fmt.Errorf("getting ram: %w", err)
	}
	ramBytes := mi.Totalram * uint64(mi.Unit)

	var st syscall.Statfs_t
	err = syscall.Statfs("/", &st)
	if err != nil {
		return nil, fmt.Errorf("getting disk: %w", err)
	}

	diskBytes := st.Blocks * uint64(st.Bsize)

	var utsname unix.Utsname
	err = unix.Uname(&utsname)
	if err != nil {
		return nil, fmt.Errorf("getting arch: %w", err)
	}

	arch := unix.ByteSliceToString(utsname.Machine[:])

	// get cert
	certContent, err := os.ReadFile(config.C.RootCertificatePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read root certificate: %w", err)
	}

	block, rest := pem.Decode(certContent)
	if block == nil || len(rest) > 0 {
		return nil, fmt.Errorf("failed to decode root certificate")
	}

	fingerprint := sha256.Sum256(block.Bytes)

	// write the config file
	nodeConfig := node.Config{
		ControlPlaneAddress:     req.ControlPlaneAddress,
		ControlPlaneFingerprint: req.ControlPlaneRootCertFingerprint,
	}

	configFile, err := os.Create(config.C.NodeConfigPath + ".tmp")
	if err != nil {
		return nil, fmt.Errorf("failed to create node config file: %w", err)
	}
	defer configFile.Close()

	err = yaml.NewEncoder(configFile).Encode(nodeConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to write node config file: %w", err)
	}

	// respond
	return &supervisor.BootstrapBeanstackResponse{
		NodeRootCertFingerprint: hex.EncodeToString(fingerprint[:]),
		MachineId:               machineId,
		Arch:                    arch,
		MachineSpec: &types.MachineSpec{
			CpuCores:  uint32(runtime.NumCPU()),
			RamBytes:  ramBytes,
			DiskBytes: diskBytes,
		},
	}, nil
}
