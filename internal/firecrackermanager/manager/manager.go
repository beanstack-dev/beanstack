package manager

import (
	"beanstack/internal/firecrackermanager/config"
	"context"
	"sync"

	"github.com/google/uuid"
)

type Manager interface {
	ScheduleMicroVm(microVm ReconcileMicroVmRequest) error
	StartTerminalServer(microVmId uuid.UUID) error
}

type manager struct {
	activeReconciliations map[uuid.UUID]*reconciliation
	queuedReconciliations map[uuid.UUID]ReconcileMicroVmRequest

	microVmStorageDirectory string
	jailerDirectory         string

	mu sync.RWMutex
}

type reconciliation struct {
	cancel context.CancelFunc
}

var Instance Manager

func Init(config config.Config) {
	Instance = &manager{
		activeReconciliations: make(map[uuid.UUID]*reconciliation),
		queuedReconciliations: make(map[uuid.UUID]ReconcileMicroVmRequest),

		microVmStorageDirectory: config.MicroVmStorageDirectory,
		jailerDirectory:         config.JailerDirectory,
	}
}
