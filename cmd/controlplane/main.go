package main

import (
	"beanstack/api/types"
	"beanstack/internal/controlplane/api/cluster"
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
	"beanstack/internal/shared/caching"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/metrics"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/fanout"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/shutdown"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/The127/go-clock"
	"github.com/The127/ioc"
	"github.com/avast/retry-go"
	"github.com/mdlayher/sdnotify"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	args.Parse()
	logging.Init(args.IsProduction())

	logging.Logger.Info("starting beanstack control plane")

	sdNotifier, err := sdnotify.New()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		logging.Logger.Panicf("failed to create systemd notifier: %v", err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer sdNotifier.Close()

	err = config.Init()
	if err != nil {
		logging.Logger.Panicf("failed to initialize config: %s", err)
	}

	dc := ioc.NewDependencyCollection()

	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) clock.Service {
		return clock.NewSystemClock()
	})

	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) tlsConfig.Provider {
		fingerprintCache := caching.NewMemoryCache[string, []byte]()

		provider, err := tlsConfig.NewProvider(tlsConfig.Options{
			CertificateChainPath: config.C.SouthboundTls.CertificatePath,
			PrivateKeyPath:       config.C.SouthboundTls.PrivateKeyPath,
			InsecureSkipVerify:   config.C.SouthboundTls.NoPeerVerification && !args.IsProduction(),
			ValidatePeerFingerprint: func(peerName string, fingerprint []byte) error {
				peerFingerprint, err := fingerprintCache.Get(peerName, func() ([]byte, error) {
					dbFactory := ioc.GetDependency[db.Factory](dp)
					dbContext, err := dbFactory.NewContext(context.TODO())
					if err != nil {
						return nil, fmt.Errorf("making db context: %w", err)
					}

					node, err := dbContext.Nodes().First(context.TODO(), repositories.NewNodeFilter().WithMachineId(peerName))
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
			logging.Logger.Panicf("failed to create tls config: %v", err)
		}

		return provider
	})

	dbConnection, err := setup.Database(dc, config.C.Db)
	if err != nil {
		logging.Logger.Panicf("failed to setup database: %s", err)
	}

	setup.Reconciler(dc)
	setup.Services(dc)

	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) fanout.Fanout[*types.Event] {
		return fanout.New[*types.Event](ctx)
	})

	peer, err := hub.NewPeer(ctx, config.C.Nats.Address)
	if err != nil {
		logging.Logger.Panicf("failed to connect to nats: %s", err)
	}
	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) *hub.Peer {
		return peer
	})

	dp := dc.BuildProvider()

	nodeConnector := hub.NewNodeConnector(dp)
	eventHandler := events.NewHandler(dp)
	leaderService := services.NewLeaderService(dp)

	quorum.RunLeaderElector(ctx, dbConnection, args.IsSingleNode(), func(isLeader bool) {
		r := ioc.GetDependency[reconciler.Reconciler](dp)

		if isLeader {
			logging.Logger.Info("elected as leader")

			err = retry.Do(
				func() error {
					return dbConnection.Migrate(ctx)
				},
				retry.Attempts(5),
				retry.Delay(time.Second*5),
				retry.DelayType(retry.FixedDelay),
				retry.OnRetry(func(n uint, err error) {
					logging.Logger.Warnf("failed to migrate database: %s, retrying in 5 seconds", err)
				}),
			)
			if err != nil {
				logging.Logger.Panicf("giving up migrating database: %s", err)
			}

			err = nodeConnector.Start(ctx)
			if err != nil {
				logging.Logger.Fatalf("failed to start agent connector: %s", err)
			}

			eventHandler.Start()

			err = peer.ConnectLeader(ctx, leaderService)
			if err != nil {
				logging.Logger.Fatalf("failed to connect to leader: %s", err)
			}

			r.SetMode(reconciler.ModeLeader)
		} else {
			r.SetMode(reconciler.ModeReplica)

			err = peer.DisconnectLeader(ctx)
			if err != nil {
				logging.Logger.Fatalf("failed to disconnect from leader: %s", err)
			}

			err = nodeConnector.Stop(ctx)
			if err != nil {
				logging.Logger.Fatalf("failed to stop agent connector: %s", err)
			}

			eventHandler.Stop()
		}
	})

	northboundListener, err := network.ListenerForUrl(config.C.Server.Northbound)
	if err != nil {
		logging.Logger.Panicf("failed to create northbound listener: %s", err)
	}

	err = northbound.StartGrpc(ctx, dp, northboundListener)
	if err != nil {
		logging.Logger.Panicf("failed to start northbound grpc server: %s", err)
	}

	southboundListener, err := network.ListenerForUrl(config.C.Server.Southbound)
	if err != nil {
		logging.Logger.Panicf("failed to create southbound listener: %s", err)
	}

	err = southbound.StartGrpc(ctx, dp, southboundListener)
	if err != nil {
		logging.Logger.Panicf("failed to start southbound grpc server: %s", err)
	}

	clusterListener, err := network.ListenerForUrl(config.C.Server.Cluster)
	if err != nil {
		logging.Logger.Panicf("failed to create cluster listener: %s", err)
	}

	err = cluster.StartGrpc(ctx, dp, clusterListener)
	if err != nil {
		logging.Logger.Panicf("failed to start cluster grpc server: %s", err)
	}

	if config.C.Metrics.Address != "" {
		metrics.StartMetricsServer(config.C.Metrics.Address)
	}

	logging.Logger.Info("ready")
	err = sdNotifier.Notify(sdnotify.Ready)
	if err != nil {
		logging.Logger.Panicf("failed to notify systemd")
	}

	shutdown.Wait(ctx, cancel)
}
