package app

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/telemetry"
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/The127/go-clock"
	"github.com/The127/ioc"
	"github.com/mdlayher/sdnotify"
)

type App interface {
	// Name provides the name of the application.
	Name() string

	// Init is a lifecycle method that initializes the application.
	// It is executed before Setup and allows for one time static initialization of libraries and global variables.
	Init() error

	// Setup is a lifecycle method that sets up application services.
	// It is executed after Init and allows for dynamic initialization of services.
	Setup(ctx context.Context, dc *ioc.DependencyCollection) error

	// Serve is a lifecycle method that starts up any apis or long-running background tasks.
	// It is executed after Setup and should return.
	Serve(ctx context.Context, dp *ioc.DependencyProvider) error

	// Run is a lifecycle method that contains the app's core logic.
	// It is executed after Serve and should not return until the application is ready to exit.
	Run(ctx context.Context, cancel context.CancelFunc, dp *ioc.DependencyProvider) error
}

type AppWithoutContainer interface {
	Name() string
	Init() error
	Serve(ctx context.Context) error
	Run(ctx context.Context, cancel context.CancelFunc) error
}

func Exec(app App) {
	execute(app.Name(), app.Init, func(ctx context.Context, cancel context.CancelFunc, sdNotifier *sdnotify.Notifier) {
		dc := ioc.NewDependencyCollection()
		registerCommonServices(dc, sdNotifier)

		err := app.Setup(ctx, dc)
		if err != nil {
			logging.FromContext(ctx).Panicf("failed to setup application services: %v", err)
		}

		dp := dc.BuildProvider()

		err = app.Serve(ctx, dp)
		if err != nil {
			logging.FromContext(ctx).Panicf("failed to serve application services: %v", err)
		}

		notifyReady(ctx, sdNotifier)

		err = app.Run(ctx, cancel, dp)
		if err != nil {
			logging.FromContext(ctx).Panicf("failed to run application: %v", err)
		}
	})
}

func ExecWithoutContainer(app AppWithoutContainer) {
	execute(app.Name(), app.Init, func(ctx context.Context, cancel context.CancelFunc, sdNotifier *sdnotify.Notifier) {
		err := app.Serve(ctx)
		if err != nil {
			logging.FromContext(ctx).Panicf("failed to serve application services: %v", err)
		}

		notifyReady(ctx, sdNotifier)

		err = app.Run(ctx, cancel)
		if err != nil {
			logging.FromContext(ctx).Panicf("failed to run application: %v", err)
		}
	})
}

func execute(name string, initialize func() error, start func(ctx context.Context, cancel context.CancelFunc, sdNotifier *sdnotify.Notifier)) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err := initialize()
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to initialize application: %v", err)
	}

	logging.FromContext(ctx).Infof("starting %s", name)

	shutdownTelemetry, err := telemetry.Setup(ctx, filepath.Base(os.Args[0]))
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to set up telemetry: %v", err)
	}
	defer flushTelemetry(ctx, shutdownTelemetry)

	sdNotifier, err := sdnotify.New()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		logging.FromContext(ctx).Panicf("failed to create systemd notifier: %v", err)
	}

	defer logging.CloseAndLog(ctx, sdNotifier, "systemd notify socket")

	start(ctx, cancel, sdNotifier)
}

func notifyReady(ctx context.Context, sdNotifier *sdnotify.Notifier) {
	logging.FromContext(ctx).Info("ready")

	err := sdNotifier.Notify(sdnotify.Ready)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to notify systemd")
	}
}

func registerCommonServices(dc *ioc.DependencyCollection, sdNotifier *sdnotify.Notifier) {
	ioc.RegisterSingleton(dc, func(_ *ioc.DependencyProvider) clock.Service {
		return clock.NewSystemClock()
	})

	// The Notifier is nil-safe: calling methods on a nil *sdnotify.Notifier is a no-op,
	// so this is safe to register even when the process isn't running under systemd.
	ioc.RegisterSingleton(dc, func(_ *ioc.DependencyProvider) *sdnotify.Notifier {
		return sdNotifier
	})
}

func flushTelemetry(ctx context.Context, shutdown telemetry.Shutdown) {
	flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := shutdown(flushCtx)
	if err != nil {
		logging.FromContext(ctx).Warnf("flushing telemetry: %v", err)
	}
}
