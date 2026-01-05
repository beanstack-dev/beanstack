package manager

import (
	"net"
	"sync"

	"beanstack/internal/agent/db"
	"beanstack/internal/qemumanager/config"

	"github.com/google/uuid"
	"github.com/gwenya/qemu-driver/driver"
)

type Manager interface {
	ScheduleInstance(instance ReconcileInstanceRequest) error
	StartTerminalServer(instanceId uuid.UUID) error
}

type manager struct {
	dbContextFactory db.Factory
	drivers          map[uuid.UUID]driver.Driver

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
	vxlanSourceAddress           net.IP
	vxlanPort                    int

	mu sync.RWMutex
}

var Instance Manager

func Init(config config.Config) {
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
		vxlanPort:                    config.VxlanPort,
		vxlanSourceAddress:           net.ParseIP(config.VxlanSourceAddress),
	}
}
