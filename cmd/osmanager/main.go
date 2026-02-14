package main

import (
	"beanstack/internal/osmanager/api"
	"beanstack/internal/osmanager/args"
	"beanstack/internal/osmanager/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/metrics"
	"beanstack/internal/shared/node"
	"beanstack/internal/shared/tlsConfig"
	supervisorApi "beanstack/internal/supervisor/api"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/shutdown"
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"

	"github.com/The127/ioc"
	"github.com/mdlayher/sdnotify"
	"gopkg.in/yaml.v3"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	args.Parse()
	logging.Init(args.IsProduction())

	logging.Logger.Info("starting beanstack os manager")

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

	var nodeConfig node.Config
	var isBootstrapped bool

	nodeConfigBytes, err := os.ReadFile(config.C.NodeConfigPath)
	if errors.Is(err, os.ErrNotExist) {
		isBootstrapped = false

	} else if err != nil {
		logging.Logger.Panicf("failed to read node config")

	} else {
		isBootstrapped = true
		err = yaml.Unmarshal(nodeConfigBytes, &nodeConfig)
		if err != nil {
			logging.Logger.Panicf("failed to unmarshal node config: %s", err)
		}
	}

	dc := ioc.NewDependencyCollection()

	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) tlsConfig.Provider {
		controlplaneFingerprint, err := hex.DecodeString(nodeConfig.ControlPlaneFingerprint)
		if err != nil {
			logging.Logger.Panicf("failed to parse ControlPlaneFingerprint in node config: %v", err)
		}

		provider, err := tlsConfig.NewProvider(tlsConfig.Options{
			CertificateChainPath: config.C.LeafCertificatePath,
			PrivateKeyPath:       config.C.PrivateKeyPath,
			InsecureSkipVerify:   config.C.NoPeerVerification && !args.IsProduction(),
			ValidatePeerFingerprint: func(_ string, fingerprint []byte) error {
				if !isBootstrapped {
					return nil
				}

				if !bytes.Equal(fingerprint, controlplaneFingerprint) {
					return fmt.Errorf("wrong fingerprint")
				}

				return nil
			},
		})
		if err != nil {
			logging.Logger.Panicf("failed to create tls config: %v", err)
		}

		return provider
	})

	dp := dc.BuildProvider()

	if config.C.MetricsApi != "" {
		metrics.StartMetricsServer(config.C.MetricsApi)
	}

	apiListener, err := network.ListenerForUrl(config.C.OsApi)
	if err != nil {
		logging.Logger.Panicf("failed to create listener: %s", err)
	}

	var bootstrapDone chan struct{}
	if !isBootstrapped {
		logging.Logger.Info("starting bootstrap")
		bootstrapDone = make(chan struct{})
	} else {
		logging.Logger.Info("starting as node")
	}

	if isBootstrapped {
		err = api.StartGrpc(ctx, apiListener, dp)
	} else {
		err = supervisorApi.StartGrpc(ctx, apiListener, dp, bootstrapDone)
	}
	if err != nil {
		logging.Logger.Panicf("failed to start grpc server: %s", err)
	}

	logging.Logger.Info("ready")
	err = sdNotifier.Notify(sdnotify.Ready)
	if err != nil {
		logging.Logger.Panicf("failed to notify systemd")
	}

	if bootstrapDone != nil {
		go func() {
			<-bootstrapDone
			// we stop the application and let it get restarted by systemd
			cancel()
		}()
	}

	shutdown.Wait(ctx, cancel)
}
