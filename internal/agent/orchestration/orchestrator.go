package orchestration

import (
	"beanstack/internal/agent/db"
	"sync"

	"github.com/google/uuid"
	"github.com/gwenya/qemu-driver/driver"
)

type Orchestrator interface {
}

type orchestrator struct {
	dbContextFactory db.Factory
	drivers          map[uuid.UUID]driver.Driver

	mu sync.RWMutex
}

func NewOrchestrator(dbContextFactory db.Factory) Orchestrator {
	return &orchestrator{}
}
