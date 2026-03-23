package manager

import (
	"fmt"
	"sync"

	"beanstack/internal/qemumanager/config"

	"github.com/google/uuid"
	"github.com/gwenya/qemu-driver/driver"
	"github.com/gwenya/qemu-driver/systemd"
)

type Manager interface {
	ScheduleInstance(instance ReconcileInstanceRequest) error
	StartTerminalServer(instanceId uuid.UUID) error
}

type manager struct {
	drivers  map[uuid.UUID]driver.Driver
	sdWaiter systemd.Waiter

	activeReconciliations map[uuid.UUID]*reconciliation
	queuedReconciliations map[uuid.UUID]ReconcileInstanceRequest

	terminalServerAgentApi       string
	terminalServerExecutablePath string
	instanceStorageDirectory     string
	instanceRuntimeDirectory     string
	qemuPath                     string
	ovmfFirmwarePath             string
	ovmfVarsPath                 string

	mu sync.RWMutex
}

var Instance Manager

func Init(config config.Config) {
	waiter, err := systemd.NewWaiter("beanstack-qemu-")
	if err != nil {
		panic(fmt.Errorf("failed to create systemd waiter: %w", err))
	}

	Instance = &manager{
		terminalServerAgentApi:       config.TerminalServerAgentApi,
		terminalServerExecutablePath: config.TerminalServerExecutablePath,
		instanceStorageDirectory:     config.InstanceStorageDirectory,
		instanceRuntimeDirectory:     config.InstanceRuntimeDirectory,
		qemuPath:                     config.QemuPath,
		ovmfFirmwarePath:             config.OvmfFirmwarePath,
		ovmfVarsPath:                 config.OvmfVarsPath,
		drivers:                      make(map[uuid.UUID]driver.Driver),
		activeReconciliations:        make(map[uuid.UUID]*reconciliation),
		queuedReconciliations:        make(map[uuid.UUID]ReconcileInstanceRequest),
		sdWaiter:                     waiter,
	}
}
