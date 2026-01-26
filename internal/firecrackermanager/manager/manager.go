package manager

import (
	"beanstack/internal/firecrackermanager/config"
	"sync"

	"github.com/google/uuid"
)

type Manager interface {
	ScheduleMicroVm(microVm ReconcileMicroVmRequest) error
	StartTerminalServer(microVmId uuid.UUID) error
}

type manager struct {
	mu sync.RWMutex
}

var Instance Manager

func Init(config config.Config) {
	Instance = &manager{}
}
