package main

import (
	"beanstack/internal/osmanager/api"
	"beanstack/internal/osmanager/args"
	"beanstack/internal/osmanager/config"
	"beanstack/internal/shared/app"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/metrics"
	"beanstack/internal/shared/node"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/shutdown"
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"

	"github.com/The127/ioc"
	"gopkg.in/yaml.v3"
)

type OsManagerApp struct {
	isBootstrapped bool
	bootstrapDone  chan struct{}
}

func (a *OsManagerApp) Name() string {
	return "OsManager"
}

func (a *OsManagerApp) Init() error {
	args.Parse()
	logging.Init(args.IsProduction())

	err := config.Init()
	if err != nil {
		return fmt.Errorf("failed to initialize config: %w", err)
	}

	return nil
}

func (a *OsManagerApp) Setup(ctx context.Context, dc *ioc.DependencyCollection) error {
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

func (a *OsManagerApp) Serve(ctx context.Context, dp *ioc.DependencyProvider) error {
	if config.C.MetricsApi != "" {
		metrics.StartMetricsServer(config.C.MetricsApi)
	}

	apiListener, err := network.ListenerForUrl(config.C.OsApi)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	if !a.isBootstrapped {
		logging.FromContext(ctx).Info("starting bootstrap")
		a.bootstrapDone = make(chan struct{})
	} else {
		logging.FromContext(ctx).Info("starting as node")
	}

	err = api.StartGrpc(ctx, apiListener, dp, a.bootstrapDone)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start grpc server: %s", err)
	}

	return nil
}

func (a *OsManagerApp) Run(ctx context.Context, cancel context.CancelFunc, dp *ioc.DependencyProvider) error {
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
	app.Exec(&OsManagerApp{})
}
