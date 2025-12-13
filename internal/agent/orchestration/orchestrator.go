package orchestration

import (
	"sync"

	"github.com/google/uuid"
	"github.com/gwenya/qemu-driver/driver"
)

type Orchestrator interface {
}

type orchestrator struct {
	drivers map[uuid.UUID]driver.Driver

	mu sync.RWMutex
}

func NewOrchestrator() Orchestrator {
	return &orchestrator{}
}
