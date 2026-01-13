package manager

import (
	"beanstack/internal/containermanager/config"
	"beanstack/internal/shared/logging"
	"context"
	"path"
	"sync"

	"github.com/google/uuid"
	"go.podman.io/storage"
)

type Manager interface {
	ScheduleContainer(container ReconcileContainerRequest) error
}

type manager struct {
	activeReconciliations    map[uuid.UUID]*reconciliation
	scheduledReconciliations map[uuid.UUID]ReconcileContainerRequest

	ociRuntimeExecutable string

	ociStore                   storage.Store
	ociRuntimeStorageDirectory string

	mu sync.Mutex
}

type reconciliation struct {
	cancel context.CancelFunc
}

var Instance Manager

func Init(config config.Config) error {
	storeOpts := storage.StoreOptions{
		GraphRoot: path.Join(config.OciImageStorageDirectory, "graph"),
		RunRoot:   path.Join(config.OciImageStorageDirectory, "run"),
	}

	store, err := storage.GetStore(storeOpts)
	if err != nil {
		logging.Logger.Panicf("opening oci storage: %v", err)
	}

	Instance = &manager{
		activeReconciliations:      make(map[uuid.UUID]*reconciliation),
		scheduledReconciliations:   make(map[uuid.UUID]ReconcileContainerRequest),
		ociStore:                   store,
		ociRuntimeStorageDirectory: config.OciRuntimeStorageDirectory,
		ociRuntimeExecutable:       config.OciRuntimeExecutable,
	}
	return nil
}
