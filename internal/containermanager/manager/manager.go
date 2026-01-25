package manager

import (
	"beanstack/internal/containermanager/config"
	"context"
	"sync"

	"github.com/google/uuid"
	"github.com/mdlayher/sdnotify"
	"github.com/opencontainers/runtime-spec/specs-go"
)

type Manager interface {
	ScheduleContainer(container ReconcileContainerRequest) error
}

type manager struct {
	activeReconciliations map[uuid.UUID]*reconciliation
	queuedReconciliations map[uuid.UUID]ReconcileContainerRequest

	ociRuntimeExecutable string

	ociImageStorageDirectory     string
	ociContainerStorageDirectory string
	ociRuntimeStorageDirectory   string

	sdNotifier *sdnotify.Notifier

	mu sync.RWMutex
}

type reconciliation struct {
	cancel context.CancelFunc
}

var Instance Manager

func Init(config config.Config, sdNotifier *sdnotify.Notifier) error {
	Instance = &manager{
		activeReconciliations: make(map[uuid.UUID]*reconciliation),
		queuedReconciliations: make(map[uuid.UUID]ReconcileContainerRequest),

		ociImageStorageDirectory:     config.OciImageStorageDirectory,
		ociContainerStorageDirectory: config.OciContainerStorageDirectory,
		ociRuntimeStorageDirectory:   config.OciRuntimeStorageDirectory,

		ociRuntimeExecutable: config.OciRuntimeExecutable,

		sdNotifier: sdNotifier,
	}
	return nil
}
