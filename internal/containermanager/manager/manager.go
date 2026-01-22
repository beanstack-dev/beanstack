package manager

import (
	"beanstack/internal/containermanager/config"
	"beanstack/internal/shared/logging"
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

	ociStore                   storage.Store
	ociRuntimeStorageDirectory string

	sdNotifier *sdnotify.Notifier

	mu sync.RWMutex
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

	store, err := storage.GetStore(storeOpts)
	if err != nil {
		logging.Logger.Panicf("opening oci storage: %v", err)
	}

	Instance = &manager{
		activeReconciliations:      make(map[uuid.UUID]*reconciliation),
		queuedReconciliations:      make(map[uuid.UUID]ReconcileContainerRequest),
		ociStore:                   store,
		ociRuntimeStorageDirectory: config.OciRuntimeStorageDirectory,
		ociRuntimeExecutable:       config.OciRuntimeExecutable,
		sdNotifier:                 sdNotifier,
	}
	return nil
}
