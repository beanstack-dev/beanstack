package main

import (
	"beanstack/internal/shared/app"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/node"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/supervisor/api"
	"beanstack/internal/supervisor/args"
	"beanstack/internal/supervisor/config"
	"beanstack/internal/supervisor/health"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/shutdown"
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"

	"github.com/The127/go-clock"
	"github.com/The127/ioc"
	"gopkg.in/yaml.v3"
)

type SupervisorApp struct {
	isBootstrapped bool
	bootstrapDone  chan struct{}
	apiListener    net.Listener
}

func (a *SupervisorApp) Name() string {
	return "Supervisor"
}

func (a *SupervisorApp) Init() error {
	args.Parse()
	logging.Init(args.IsProduction())

	err := config.Init()
	if err != nil {
		return fmt.Errorf("failed to initialize config: %w", err)
	}

	return nil
}

func (a *SupervisorApp) Setup(ctx context.Context, dc *ioc.DependencyCollection) error {
	var nodeConfig node.Config

	nodeConfigBytes, err := os.ReadFile(config.C.NodeConfigPath)
	if errors.Is(err, os.ErrNotExist) {
		a.isBootstrapped = false
	} else if err != nil {
		return fmt.Errorf("failed to read node config: %w", err)
	} else {
		a.isBootstrapped = true

		err = yaml.Unmarshal(nodeConfigBytes, &nodeConfig)
		if err != nil {
			return fmt.Errorf("failed to unmarshal node config: %w", err)
		}
	}

	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) tlsConfig.Provider {
		controlplaneFingerprint, err := hex.DecodeString(nodeConfig.ControlPlaneFingerprint)
		if err != nil {
			logging.FromContext(ctx).Panicf("failed to parse ControlPlaneFingerprint in node config: %v", err)
		}

		provider, err := tlsConfig.NewProvider(tlsConfig.Options{
			Clock:                ioc.GetDependency[clock.Service](dp),
			CertificateChainPath: config.C.LeafCertificatePath,
			PrivateKeyPath:       config.C.PrivateKeyPath,
			InsecureSkipVerify:   config.C.NoPeerVerification && !args.IsProduction(),
			ValidatePeerFingerprint: func(_ string, fingerprint []byte) error {
				if !a.isBootstrapped {
					return nil
				}

				if !bytes.Equal(fingerprint, controlplaneFingerprint) {
					return fmt.Errorf("wrong fingerprint")
				}

				return nil
			},
		})
		if err != nil {
			logging.FromContext(ctx).Panicf("failed to create tls config: %v", err)
		}

		return provider
	})

	return nil
}

func (a *SupervisorApp) Serve(ctx context.Context, dp *ioc.DependencyProvider) error {
	if !a.isBootstrapped {
		logging.FromContext(ctx).Info("starting bootstrap")

		a.bootstrapDone = make(chan struct{})

		apiListener, err := network.ListenerForURL(config.C.SupervisorAPI)
		if err != nil {
			logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
		}

		a.apiListener = apiListener

		err = api.StartConnect(ctx, apiListener, dp, a.bootstrapDone, api.Settings{
			NodeConfigPath:     config.C.NodeConfigPath,
			MgmtEndpointPort:   config.C.MgmtEndpointPort,
			HealthEndpointPort: config.C.HealthEndpointPort,
		})
		if err != nil {
			logging.FromContext(ctx).Panicf("failed to start api server: %s", err)
		}
	} else {
		logging.FromContext(ctx).Info("starting as node")
		health.StartHealthServer(config.C.HealthAPI, ioc.GetDependency[clock.Service](dp), healthChecks())
	}

	return nil
}

func (a *SupervisorApp) Run(ctx context.Context, cancel context.CancelFunc, _ *ioc.DependencyProvider) error {
	if a.apiListener != nil {
		defer logging.CloseAndLog(ctx, a.apiListener, "supervisor api listener")
	}

	if a.bootstrapDone != nil {
		go func() {
			<-a.bootstrapDone
			// we stop the application and let it get restarted by systemd
			cancel()
		}()
	}

	shutdown.Wait(ctx, cancel)

	return nil
}

func main() {
	app.Exec(&SupervisorApp{})
}

func healthChecks() []health.Check {
	return []health.Check{
		{
			ServiceName: "Agent",
			Endpoint:    config.C.AgentHealth,
		},
		{
			ServiceName: "ContainerManager",
			Endpoint:    config.C.ContainerManagerHealth,
		},
		{
			ServiceName: "MicroVmManager",
			Endpoint:    config.C.MicroVMManagerHealth,
		},
		{
			ServiceName: "QemuManager",
			Endpoint:    config.C.QemuManagerHealth,
		},
		{
			ServiceName: "NetworkManager",
			Endpoint:    config.C.NetworkManagerHealth,
		},
		{
			ServiceName: "StorageManager",
			Endpoint:    config.C.StorageManagerHealth,
		},
		{
			ServiceName: "VolumeService",
			Endpoint:    config.C.VolumeServiceHealth,
		},
		{
			ServiceName: "MetadataService",
			Endpoint:    config.C.MetadataServiceHealth,
		},
		{
			ServiceName: "MetadataRelay",
			Endpoint:    config.C.MetadataRelayHealth,
		},
		{
			ServiceName: "Dhcp",
			Endpoint:    config.C.DhcpHealth,
		},
		{
			ServiceName: "Dhcp6",
			Endpoint:    config.C.Dhcp6Health,
		},
		{
			ServiceName: "Dns",
			Endpoint:    config.C.DNSHealth,
		},
	}
}
