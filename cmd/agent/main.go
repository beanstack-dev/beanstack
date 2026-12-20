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
	"github.com/avast/retry-go"
	"gopkg.in/yaml.v3"
)

type AgentApp struct {
	sweeper sweeper.Sweeper
}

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

func (a *AgentApp) Serve(ctx context.Context) error {
	clockService := clock.NewSystemClock()

	nodeConfig, err := readNodeConfig()
	if err != nil {
		return err
	}

	tlsConfigProvider, err := newTLSConfigProvider(clockService, nodeConfig)
	if err != nil {
		return fmt.Errorf("failed to create tls config: %w", err)
	}

	dbConnection, err := setup.Database(config.C.Db)
	if err != nil {
		return fmt.Errorf("failed to setup database: %w", err)
	}

	dbFactory := db.NewDbFactory(dbConnection)
	terminalService := services.NewTerminalService()
	eventFanout := fanout.New[*types.Event]()

	reconcilerService := reconciler.New(
		clockService,
		dbFactory,
		eventFanout,
		config.C.ImageStorageDirectory,
		config.C.QemuManagerAPI,
		config.C.MicroVMManagerAPI,
		config.C.ContainerManagerAPI,
		config.C.NetworkManagerAPI,
	)

	a.sweeper = sweeper.New(
		clockService,
		dbFactory,
		eventFanout,
		config.C.QemuManagerAPI,
		config.C.MicroVMManagerAPI,
		config.C.ContainerManagerAPI,
	)

	mediator := setup.Mediator(setup.Dependencies{
		DBFactory:       dbFactory,
		Reconciler:      reconcilerService,
		EventFanout:     eventFanout,
		Endpoints:       endpointsOf(config.C),
		Clock:           clockService,
		TerminalService: terminalService,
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

	err = healthCheck.RunHealthServer(ctx, config.C.Monitoring.HealthSocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start health server: %s", err)
	}

	mgmtListener, err := network.ListenerForURL(config.C.Server.ManagementAPI)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = management.StartConnect(ctx, tlsConfigProvider, mediator, mgmtListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start api server: %s", err)
	}

	metadataListener, err := network.ListenerForURL(config.C.Server.MetadataAPI)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = metadata.StartConnect(ctx, dbFactory, nodeConfig, tlsConfigProvider, metadataListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start metadata api server: %s", err)
	}

	dhcpListener, err := network.ListenerForURL(config.C.Server.DhcpAPI)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = dhcp.StartConnect(ctx, dbFactory, dhcpListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start dhcp api server: %s", err)
	}

	dnsListener, err := network.ListenerForURL(config.C.Server.DNSAPI)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = dns.StartConnect(ctx, dbFactory, nodeConfig, tlsConfigProvider, dnsListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start dns api server: %s", err)
	}

	terminalListener, err := network.ListenerForURL(config.C.Server.TerminalAPI)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = terminal.StartConnect(ctx, terminalService, terminalListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start terminal api server: %s", err)
	}

	qemuListener, err := network.ListenerForURL(config.C.Server.QemuAPI)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = qemu.StartConnect(ctx, dbFactory, reconcilerService, eventFanout, qemuListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start qemu api server: %s", err)
	}

	containerListener, err := network.ListenerForURL(config.C.Server.ContainerAPI)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = container.StartConnect(ctx, dbFactory, reconcilerService, eventFanout, containerListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start container api server: %s", err)
	}

	microVMListener, err := network.ListenerForURL(config.C.Server.MicroVMAPI)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = microvm.StartConnect(ctx, dbFactory, reconcilerService, eventFanout, microVMListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start micro vm api server: %s", err)
	}

	return nil
}

func (a *AgentApp) Run(ctx context.Context, cancel context.CancelFunc) error {
	go a.sweeper.Run(ctx)

	shutdown.Wait(ctx, cancel)

	return nil
}

func readNodeConfig() (node.Config, error) {
	nodeConfigBytes, err := os.ReadFile(config.C.NodeConfigPath)
	if err != nil {
		return node.Config{}, fmt.Errorf("failed to read node config: %w", err)
	}

	var nodeConfig node.Config

	err = yaml.Unmarshal(nodeConfigBytes, &nodeConfig)
	if err != nil {
		return node.Config{}, fmt.Errorf("failed to parse node config: %w", err)
	}

	return nodeConfig, nil
}

func newTLSConfigProvider(clockService clock.Service, nodeConfig node.Config) (tlsConfig.Provider, error) {
	controlPlaneFingerprint, err := hex.DecodeString(nodeConfig.ControlPlaneFingerprint)
	if err != nil {
		return nil, fmt.Errorf("failed to parse ControlPlaneFingerprint in node config: %w", err)
	}

	return tlsConfig.NewProvider(tlsConfig.Options{
		Clock:                clockService,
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
	app.ExecWithoutContainer(&AgentApp{})
}
