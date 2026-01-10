package manager

import (
	"fmt"
	"sync"

	"beanstack/internal/agent/db"
	"beanstack/internal/qemumanager/config"

	"github.com/google/uuid"
	"github.com/gwenya/qemu-driver/driver"
	"github.com/gwenya/qemu-driver/pidfd"
)

type Manager interface {
	ScheduleInstance(instance ReconcileInstanceRequest) error
	StartTerminalServer(instanceId uuid.UUID) error
}

type manager struct {
	dbContextFactory db.Factory
	drivers          map[uuid.UUID]driver.Driver
	pidfdWaiter      pidfd.Waiter

	activeReconciliations    map[uuid.UUID]*reconciliation
	scheduledReconciliations map[uuid.UUID]ReconcileInstanceRequest

	terminalServerAgentApi       string
	terminalServerExecutablePath string
	instanceStorageDirectory     string
	instanceRuntimeDirectory     string
	imageStorageDirectory        string
	qemuPath                     string
	ovmfFirmwarePath             string
	ovmfVarsPath                 string

	mu sync.RWMutex
}

var Instance Manager

func Init(config config.Config) {
	waiter, err := pidfd.NewWaiter()
	if err != nil {
		panic(fmt.Errorf("failed to create pidfd waiter: %w", err))
	}

	Instance = &manager{
		terminalServerAgentApi:       config.TerminalServerAgentApi,
		terminalServerExecutablePath: config.TerminalServerExecutablePath,
		instanceStorageDirectory:     config.InstanceStorageDirectory,
		instanceRuntimeDirectory:     config.InstanceRuntimeDirectory,
		imageStorageDirectory:        config.ImageStorageDirectory,
		qemuPath:                     config.QemuPath,
		ovmfFirmwarePath:             config.OvmfFirmwarePath,
		ovmfVarsPath:                 config.OvmfVarsPath,
		drivers:                      make(map[uuid.UUID]driver.Driver),
		activeReconciliations:        make(map[uuid.UUID]*reconciliation),
		scheduledReconciliations:     make(map[uuid.UUID]ReconcileInstanceRequest),
		pidfdWaiter:                  waiter,
	}
}
