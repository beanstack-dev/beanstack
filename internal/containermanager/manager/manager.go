package manager

import (
	"beanstack/internal/containermanager/config"
	"context"
	"sync"

	"github.com/google/uuid"
)

type Manager interface {
	ScheduleContainer(container ReconcileContainerRequest) error
}

type manager struct {
	activeReconciliations    map[uuid.UUID]*reconciliation
	scheduledReconciliations map[uuid.UUID]ReconcileContainerRequest

	ociRuntimeExecutable string

	ociImageStorageDirectory   string
	ociRuntimeStorageDirectory string

	mu sync.Mutex
}

type reconciliation struct {
	cancel context.CancelFunc
}

var Instance Manager

func Init(config config.Config) error {
	Instance = &manager{
		activeReconciliations:      make(map[uuid.UUID]*reconciliation),
		scheduledReconciliations:   make(map[uuid.UUID]ReconcileContainerRequest),
		ociImageStorageDirectory:   config.OciImageStorageDirectory,
		ociRuntimeStorageDirectory: config.OciRuntimeStorageDirectory,
		ociRuntimeExecutable:       config.OciRuntimeExecutable,
	}
	return nil
}
