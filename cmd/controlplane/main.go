package main

import (
	"beanstack/api/types"
	"beanstack/internal/controlplane/api/northbound"
	"beanstack/internal/controlplane/api/southbound"
	"beanstack/internal/controlplane/args"
	"beanstack/internal/controlplane/config"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/events"
	"beanstack/internal/controlplane/hub"
	"beanstack/internal/controlplane/quorum"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/controlplane/setup"
	"beanstack/internal/shared/app"
	"beanstack/internal/shared/caching"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/shutdown"
	"bytes"
	"context"
	"fmt"
	"time"

	"codeberg.org/gwenya/go-fanout"
	"github.com/The127/go-clock"
	"github.com/avast/retry-go"
)

type ControlPlaneApp struct {
	dbConnection db.Database
}

func (a *ControlPlaneApp) Name() string {
	return "ControlPlane"
}

func (a *ControlPlaneApp) Init() error {
	args.Parse()
	logging.Init(args.IsProduction())

	err := config.Init()
	if err != nil {
		return fmt.Errorf("failed to initialize config: %w", err)
	}

	return nil
}

func (a *ControlPlaneApp) Serve(ctx context.Context) error {
	clockService := clock.NewSystemClock()

	dbConnection, err := setup.Database(config.C.Db)
	if err != nil {
		return fmt.Errorf("failed to setup database: %w", err)
	}

	a.dbConnection = dbConnection

	dbFactory := db.NewFactory(dbConnection)

	tlsConfigProvider, err := newTLSConfigProvider(clockService, dbFactory)
	if err != nil {
		return fmt.Errorf("failed to create tls config: %w", err)
	}

	identifierLookup, err := setup.IdentifierLookup(ctx, dbFactory)
	if err != nil {
		return fmt.Errorf("failed to create identifier lookup: %w", err)
	}

	peer, err := hub.NewPeer(config.C.Nats.Address)
	if err != nil {
		return fmt.Errorf("failed to connect to nats: %w", err)
	}

	eventFanout := fanout.New[*types.Event]()
	reconcilerService := reconciler.New(dbFactory, peer, tlsConfigProvider, config.C.CephConfigPath)

	mediator := setup.Mediator(setup.Dependencies{
		DBFactory:         dbFactory,
		Reconciler:        reconcilerService,
		IdentifierLookup:  identifierLookup,
		ImageStorage:      services.NewImageStorage(config.C.Images.StoragePath, config.C.Images.TempPath),
		Southbound:        services.Southbound{Address: config.C.Cluster.SouthboundAddress},
		TLSConfigProvider: tlsConfigProvider,
		EventFanout:       eventFanout,
	})

	nodeConnector := hub.NewNodeConnector(dbFactory, eventFanout, tlsConfigProvider)
	eventHandler := events.NewHandler(dbFactory, reconcilerService, eventFanout)
	leaderService := services.NewLeaderService(reconcilerService)

	quorum.RunLeaderElector(ctx, a.dbConnection, args.IsSingleNode(), func(isLeader bool) {
		if isLeader {
			logging.FromContext(ctx).Info("elected as leader")

			err := retry.Do(
				func() error {
					return a.dbConnection.Migrate(ctx)
				},
				retry.Attempts(5),
				retry.Delay(time.Second*5),
				retry.DelayType(retry.FixedDelay),
				retry.OnRetry(func(_ uint, err error) {
					logging.FromContext(ctx).Warnf("failed to migrate database: %s, retrying in 5 seconds", err)
				}),
			)
			if err != nil {
				logging.FromContext(ctx).Panicf("giving up migrating database: %s", err)
			}

			err = nodeConnector.Start(ctx)
			if err != nil {
				logging.FromContext(ctx).Fatalf("failed to start agent connector: %s", err)
			}

			eventHandler.Start()

			err = peer.ConnectLeader(leaderService)
			if err != nil {
				logging.FromContext(ctx).Fatalf("failed to connect to leader: %s", err)
			}

			reconcilerService.SetMode(reconciler.ModeLeader)
		} else {
			reconcilerService.SetMode(reconciler.ModeReplica)

			err := peer.DisconnectLeader()
			if err != nil {
				logging.FromContext(ctx).Fatalf("failed to disconnect from leader: %s", err)
			}

			err = nodeConnector.Stop(ctx)
			if err != nil {
				logging.FromContext(ctx).Fatalf("failed to stop agent connector: %s", err)
			}

			eventHandler.Stop()
		}
	})

	northboundListener, err := network.ListenerForURL(config.C.Server.Northbound)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create northbound listener: %s", err)
	}

	err = northbound.StartConnect(ctx, mediator, northboundListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start northbound api server: %s", err)
	}

	southboundListener, err := network.ListenerForURL(config.C.Server.Southbound)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create southbound listener: %s", err)
	}

	err = southbound.StartConnect(ctx, mediator, tlsConfigProvider, southboundListener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start southbound api server: %s", err)
	}

	return nil
}

func (a *ControlPlaneApp) Run(ctx context.Context, cancel context.CancelFunc) error {
	shutdown.Wait(ctx, cancel)
	return nil
}

func newTLSConfigProvider(clockService clock.Service, dbFactory db.Factory) (tlsConfig.Provider, error) {
	fingerprintCache := caching.NewMemoryCache[string, []byte]()

	provider, err := tlsConfig.NewProvider(tlsConfig.Options{
		Clock:                clockService,
		CertificateChainPath: config.C.SouthboundTLS.CertificatePath,
		PrivateKeyPath:       config.C.SouthboundTLS.PrivateKeyPath,
		InsecureSkipVerify:   config.C.SouthboundTLS.NoPeerVerification && !args.IsProduction(),
		ValidatePeerFingerprint: func(peerName string, fingerprint []byte) error {
			peerFingerprint, err := fingerprintCache.Get(peerName, func() ([]byte, error) {
				dbContext, err := dbFactory.NewContext(context.TODO())
				if err != nil {
					return nil, fmt.Errorf("making db context: %w", err)
				}

				node, err := dbContext.Nodes().First(context.TODO(), repositories.NewNodeFilter().WithMachineID(peerName))
				if err != nil {
					return nil, fmt.Errorf("querying node from db: %w", err)
				}

				return node.GetCertificateFingerprint(), nil
			})
			if err != nil {
				return err
			}

			if !bytes.Equal(fingerprint, peerFingerprint) {
				return fmt.Errorf("wrong fingerprint for node %s", peerName)
			}

			return nil
		},
	})
	if err != nil {
		return nil, fmt.Errorf("creating tls config provider: %w", err)
	}

	return provider, nil
}

func main() {
	app.ExecWithoutContainer(&ControlPlaneApp{})
}
