package manager

import (
	"beanstack/internal/microvmmanager/config"
	"context"
	"net"

	"github.com/google/uuid"
)

type Manager interface {
	StartTerminalServer(vmId uuid.UUID) error
	CreateVm(ctx context.Context, opts CreateVmOptions) error
	ModifyVm(ctx context.Context, opts ModifyVmOptions) error
	StartVm(ctx context.Context, id uuid.UUID) error
	StopVm(ctx context.Context, id uuid.UUID) error
	RestartVm(ctx context.Context, id uuid.UUID) error
	DeleteVm(ctx context.Context, id uuid.UUID) error
}

type CreateVmOptions struct {
	Id           uuid.UUID
	CpuCores     uint32
	RamBytes     uint64
	DiskBytes    uint64
	ReadonlyDisk bool
	Kernel       string
	Image        string
	Networks     []NetworkOptions
}

type ModifyVmOptions struct {
	Id           uuid.UUID
	CpuCores     uint32
	RamBytes     uint64
	DiskBytes    uint64
	ReadonlyDisk bool
	Networks     []NetworkOptions
}

type NetworkOptions struct {
	AdapterName string
	MacAddress  net.HardwareAddr
}

type manager struct {
	eventHandler EventHandler

	terminalServerAgentApi       string
	terminalServerExecutablePath string
	instanceStorageDirectory     string
	instanceRuntimeDirectory     string
	cloudHypervisorPath          string
}

var Instance Manager

func Init(config config.Config, eventHandler EventHandler) {
	Instance = &manager{
		eventHandler:                 eventHandler,
		terminalServerAgentApi:       config.TerminalServerAgentApi,
		terminalServerExecutablePath: config.TerminalServerExecutablePath,
		instanceStorageDirectory:     config.InstanceStorageDirectory,
		instanceRuntimeDirectory:     config.InstanceRuntimeDirectory,
		cloudHypervisorPath:          config.CloudHypervisorPath,
	}
}

func (m *manager) CreateVm(_ context.Context, _ CreateVmOptions) error {
	//TODO implement me
	panic("implement me")
}

func (m *manager) ModifyVm(_ context.Context, _ ModifyVmOptions) error {
	//TODO implement me
	panic("implement me")
}

func (m *manager) StartVm(_ context.Context, _ uuid.UUID) error {
	//TODO implement me
	panic("implement me")
}

func (m *manager) StopVm(_ context.Context, _ uuid.UUID) error {
	//TODO implement me
	panic("implement me")
}

func (m *manager) RestartVm(_ context.Context, _ uuid.UUID) error {
	//TODO implement me
	panic("implement me")
}

func (m *manager) DeleteVm(_ context.Context, _ uuid.UUID) error {
	//TODO implement me
	panic("implement me")
}

func (m *manager) StartTerminalServer(_ uuid.UUID) error {
	//TODO implement me
	panic("implement me")
}
