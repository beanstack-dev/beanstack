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
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/services"
	"beanstack/internal/agent/setup"
	"beanstack/internal/agent/sweeper"
	"beanstack/internal/shared/app"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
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
	"github.com/The127/go-clock"
	"github.com/The127/ioc"
	"github.com/The127/mediatr"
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

	ioc.RegisterSingleton(dc, func(_ *ioc.DependencyProvider) node.Config {
		return nodeConfig
	})

	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) tlsConfig.Provider {
		provider, err := tlsConfig.NewProvider(tlsConfig.Options{
			Clock:                ioc.GetDependency[clock.Service](dp),
			CertificateChainPath: config.C.TLS.CertificatePath,
			PrivateKeyPath:       config.C.TLS.PrivateKeyPath,
			InsecureSkipVerify:   config.C.TLS.NoPeerVerification && !args.IsProduction(),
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

	ioc.RegisterSingleton(dc, func(_ *ioc.DependencyProvider) fanout.Fanout[*types.Event] {
		return fanout.New[*types.Event]()
	})

	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) mediatr.Mediator {
		return setup.Mediator(setup.Dependencies{
			DBFactory:       ioc.GetDependency[db.Factory](dp),
			Reconciler:      ioc.GetDependency[reconciler.Reconciler](dp),
			EventFanout:     ioc.GetDependency[fanout.Fanout[*types.Event]](dp),
			Endpoints:       endpointsOf(config.C),
			Clock:           ioc.GetDependency[clock.Service](dp),
			TerminalService: ioc.GetDependency[services.TerminalService](dp),
		})
	})

	err = retry.Do(
		func() error {
			return dbConnection.Migrate(ctx)
		},
		retry.Attempts(5),
		retry.Delay(time.Second*5),
		retry.DelayType(retry.FixedDelay),
		retry.OnRetry(func(_ uint, err error) {
			logging.FromContext(ctx).Warnf("failed to migrate database: %s, retrying in 5 seconds", err)
		}),
	)
	if err != nil {
		return fmt.Errorf("failed to migrate database: %w", err)
	}

	return nil
}

func (a *AgentApp) Serve(ctx context.Context, dp *ioc.DependencyProvider) error {
	err := healthCheck.RunHealthServer(ctx, config.C.Monitoring.HealthSocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start health server: %s", err)
	}

	mgmtListener, err := network.ListenerForURL(config.C.Server.ManagementAPI)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = management.StartConnect(ctx, ioc.GetDependency[tlsConfig.Provider](dp), ioc.GetDependency[mediatr.Mediator](dp), mgmtListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start api server: %s", err)
	}

	metadataListener, err := network.ListenerForURL(config.C.Server.MetadataAPI)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = metadata.StartConnect(ctx, ioc.GetDependency[db.Factory](dp), ioc.GetDependency[node.Config](dp), ioc.GetDependency[tlsConfig.Provider](dp), metadataListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start metadata api server: %s", err)
	}

	dhcpListener, err := network.ListenerForURL(config.C.Server.DhcpAPI)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = dhcp.StartConnect(ctx, ioc.GetDependency[db.Factory](dp), dhcpListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start dhcp api server: %s", err)
	}

	dnsListener, err := network.ListenerForURL(config.C.Server.DNSAPI)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = dns.StartConnect(ctx, ioc.GetDependency[db.Factory](dp), ioc.GetDependency[node.Config](dp), ioc.GetDependency[tlsConfig.Provider](dp), dnsListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start dns api server: %s", err)
	}

	terminalListener, err := network.ListenerForURL(config.C.Server.TerminalAPI)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = terminal.StartConnect(ctx, ioc.GetDependency[services.TerminalService](dp), terminalListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start terminal api server: %s", err)
	}

	qemuListener, err := network.ListenerForURL(config.C.Server.QemuAPI)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = qemu.StartConnect(ctx, ioc.GetDependency[db.Factory](dp), ioc.GetDependency[reconciler.Reconciler](dp), ioc.GetDependency[fanout.Fanout[*types.Event]](dp), qemuListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start qemu api server: %s", err)
	}

	containerListener, err := network.ListenerForURL(config.C.Server.ContainerAPI)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = container.StartConnect(ctx, ioc.GetDependency[db.Factory](dp), ioc.GetDependency[reconciler.Reconciler](dp), ioc.GetDependency[fanout.Fanout[*types.Event]](dp), containerListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start container api server: %s", err)
	}

	microVMListener, err := network.ListenerForURL(config.C.Server.MicroVMAPI)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = microvm.StartConnect(ctx, ioc.GetDependency[db.Factory](dp), ioc.GetDependency[reconciler.Reconciler](dp), ioc.GetDependency[fanout.Fanout[*types.Event]](dp), microVMListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start micro vm api server: %s", err)
	}

	return nil
}

func (a *AgentApp) Run(ctx context.Context, cancel context.CancelFunc, dp *ioc.DependencyProvider) error {
	go ioc.GetDependency[sweeper.Sweeper](dp).Run(ctx)

	shutdown.Wait(ctx, cancel)

	return nil
}

func endpointsOf(c config.Config) services.Endpoints {
	return services.Endpoints{
		ContainerManagerAPI: c.ContainerManagerAPI,
		MicroVMManagerAPI:   c.MicroVMManagerAPI,
		QemuManagerAPI:      c.QemuManagerAPI,
		NetworkManagerAPI:   c.NetworkManagerAPI,
		StorageManagerAPI:   c.StorageManagerAPI,
		VolumeServiceAPI:    c.VolumeServiceAPI,
	}
}

func main() {
	app.Exec(&AgentApp{})
}
