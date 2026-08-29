package main

import (
	"beanstack/api/types"
	"beanstack/internal/agent/api/container"
	"beanstack/internal/agent/api/dhcp"
	"beanstack/internal/agent/api/dns"
	"beanstack/internal/agent/api/management"
	"beanstack/internal/agent/api/metadata"
	"beanstack/internal/agent/api/microvm"
	"beanstack/internal/agent/api/qemu"
	"beanstack/internal/agent/api/terminal"
	"beanstack/internal/agent/args"
	"beanstack/internal/agent/config"
	"beanstack/internal/agent/setup"
	"beanstack/internal/agent/sweeper"
	"beanstack/internal/shared/app"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/metrics"
	"beanstack/internal/shared/node"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/shutdown"
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"time"

	"codeberg.org/gwenya/go-fanout"
	"github.com/The127/ioc"
	"github.com/avast/retry-go"
	"gopkg.in/yaml.v3"
)

type AgentApp struct{}

func (a *AgentApp) Name() string {
	return "Agent"
}

func (a *AgentApp) Init() error {
	args.Parse()
	logging.Init(args.IsProduction())

	err := config.Init()
	if err != nil {
		return fmt.Errorf("failed to initialize config: %w", err)
	}

	return nil
}

func (a *AgentApp) Setup(ctx context.Context, dc *ioc.DependencyCollection) error {
	nodeConfigBytes, err := os.ReadFile(config.C.NodeConfigPath)
	if err != nil {
		return fmt.Errorf("failed to read node config: %w", err)
	}

	var nodeConfig node.Config

	err = yaml.Unmarshal(nodeConfigBytes, &nodeConfig)
	if err != nil {
		return fmt.Errorf("failed to parse node config: %w", err)
	}

	controlPlaneFingerprint, err := hex.DecodeString(nodeConfig.ControlPlaneFingerprint)
	if err != nil {
		return fmt.Errorf("failed to parse ControlPlaneFingerprint in node config: %w", err)
	}

	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) node.Config {
		return nodeConfig
	})

	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) tlsConfig.Provider {
		provider, err := tlsConfig.NewProvider(tlsConfig.Options{
			CertificateChainPath: config.C.Tls.CertificatePath,
			PrivateKeyPath:       config.C.Tls.PrivateKeyPath,
			InsecureSkipVerify:   config.C.Tls.NoPeerVerification && !args.IsProduction(),
			ValidatePeerFingerprint: func(_ string, fingerprint []byte) error {
				if !bytes.Equal(fingerprint, controlPlaneFingerprint) {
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

	setup.Reconciler(dc, config.C)
	setup.Sweeper(dc, config.C)

	dbConnection, err := setup.Database(dc, config.C.Db)
	if err != nil {
		return fmt.Errorf("failed to setup database: %w", err)
	}

	setup.Services(dc)

	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) fanout.Fanout[*types.Event] {
		return fanout.New[*types.Event]()
	})

	err = retry.Do(
		func() error {
			return dbConnection.Migrate(ctx)
		},
		retry.Attempts(5),
		retry.Delay(time.Second*5),
		retry.DelayType(retry.FixedDelay),
		retry.OnRetry(func(n uint, err error) {
			logging.FromContext(ctx).Warnf("failed to migrate database: %s, retrying in 5 seconds", err)
		}),
	)
	if err != nil {
		return fmt.Errorf("failed to migrate database: %w", err)
	}

	return nil
}

func (a *AgentApp) Serve(ctx context.Context, dp *ioc.DependencyProvider) error {
	err := healthCheck.RunHealthServer(config.C.Monitoring.HealthSocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start health server: %s", err)
	}

	mgmtListener, err := network.ListenerForUrl(config.C.Server.ManagementApi)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = management.StartGrpc(ctx, dp, mgmtListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start grpc server: %s", err)
	}

	metadataListener, err := network.ListenerForUrl(config.C.Server.MetadataApi)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = metadata.StartGrpc(ctx, dp, metadataListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start metadata grpc server: %s", err)
	}

	dhcpListener, err := network.ListenerForUrl(config.C.Server.DhcpApi)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = dhcp.StartGrpc(ctx, dp, dhcpListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start dhcp grpc server: %s", err)
	}

	dnsListener, err := network.ListenerForUrl(config.C.Server.DnsApi)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = dns.StartGrpc(ctx, dp, dnsListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start dns grpc server: %s", err)
	}

	terminalListener, err := network.ListenerForUrl(config.C.Server.TerminalApi)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = terminal.StartGrpc(ctx, dp, terminalListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start terminal grpc server: %s", err)
	}

	qemuListener, err := network.ListenerForUrl(config.C.Server.QemuApi)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = qemu.StartGrpc(ctx, dp, qemuListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start qemu grpc server: %s", err)
	}

	containerListener, err := network.ListenerForUrl(config.C.Server.ContainerApi)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = container.StartGrpc(ctx, dp, containerListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start container grpc server: %s", err)
	}

	microVmListener, err := network.ListenerForUrl(config.C.Server.MicroVmApi)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = microvm.StartGrpc(ctx, dp, microVmListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start micro vm grpc server: %s", err)
	}

	if config.C.Monitoring.Metrics != "" {
		metrics.StartMetricsServer(config.C.Monitoring.Metrics)
	}

	return nil
}

func (a *AgentApp) Run(ctx context.Context, cancel context.CancelFunc, dp *ioc.DependencyProvider) error {
	go ioc.GetDependency[sweeper.Sweeper](dp).Run(ctx)

	shutdown.Wait(ctx, cancel)
	return nil
}

func main() {
	app.Exec(&AgentApp{})
}
