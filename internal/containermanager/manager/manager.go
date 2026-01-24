package manager

import (
	"beanstack/internal/containermanager/config"
	"context"
	"sync"

	"github.com/google/uuid"
	"github.com/mdlayher/sdnotify"
	"go.podman.io/storage"
)

type Manager interface {
	ScheduleContainer(container ReconcileContainerRequest) error
}

type manager struct {
	activeReconciliations map[uuid.UUID]*reconciliation
	queuedReconciliations map[uuid.UUID]ReconcileContainerRequest

	ociRuntimeExecutable string

	ociRuntimeStorageDirectory string

	sdNotifier *sdnotify.Notifier

	mu        sync.RWMutex
	storeOpts storage.StoreOptions
}

type reconciliation struct {
	cancel context.CancelFunc
}

var Instance Manager

func Init(config config.Config, sdNotifier *sdnotify.Notifier) error {
	storeOpts := storage.StoreOptions{
		GraphRoot: config.OciImageStorageDirectory + "/graph",
		RunRoot:   config.OciImageStorageDirectory + "/run",
	}

	Instance = &manager{
		activeReconciliations:      make(map[uuid.UUID]*reconciliation),
		queuedReconciliations:      make(map[uuid.UUID]ReconcileContainerRequest),
		ociRuntimeStorageDirectory: config.OciRuntimeStorageDirectory,
		ociRuntimeExecutable:       config.OciRuntimeExecutable,
		sdNotifier:                 sdNotifier,
		storeOpts:                  storeOpts,
	}
	return nil
}
