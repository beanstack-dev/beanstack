package models

import (
	"beanstack/internal/shared/types"
	"beanstack/internal/utils/change"
	"errors"

	"github.com/google/uuid"
)

type ContainerChange int

const (
	ContainerStatusChange ContainerChange = iota
	ContainerPlacementStatusChange
)

type ContainerPlacementStatus string

const (
	ContainerPlacementStatusPending ContainerPlacementStatus = "pending"
	ContainerPlacementStatusPlaced  ContainerPlacementStatus = "placed"
	ContainerPlacementStatusFailed  ContainerPlacementStatus = "failed"
)

type ContainerProcess struct {
	Args            []string
	Cwd             string
	Env             map[string]string
	Terminal        *bool
	NoNewPrivileges *bool
}

func NewContainerProcess(args []string, cwd string, env map[string]string, terminal *bool, noNewPrivileges *bool) *ContainerProcess {
	return &ContainerProcess{
		Args:            args,
		Cwd:             cwd,
		Env:             env,
		Terminal:        terminal,
		NoNewPrivileges: noNewPrivileges,
	}
}

type Container struct {
	Base
	change.List[ContainerChange]

	cpuQuotaUs       uint32
	cpuPeriodUs      uint32
	memoryLimitBytes uint64

	readonlyRoot bool

	image         string
	imageMetadata string

	networkOrder []uuid.UUID

	hostName string
	process  *ContainerProcess

	state types.ContainerState

	placementStatus ContainerPlacementStatus
	placementError  *string

	serialNumber string
}

func NewContainer(
	id uuid.UUID,
	cpuQuotaUs uint32,
	cpuPeriodUs uint32,
	memoryLimitBytes uint64,
	readonlyRoot bool,
	image string,
	imageMetadata string,
	networkOrder []uuid.UUID,
	hostName string,
	process *ContainerProcess,
	state types.ContainerState,
	serialNumber string,
) *Container {
	return &Container{
		Base:             NewBaseWithID(id),
		List:             change.NewChanges[ContainerChange](),
		cpuQuotaUs:       cpuQuotaUs,
		cpuPeriodUs:      cpuPeriodUs,
		memoryLimitBytes: memoryLimitBytes,
		readonlyRoot:     readonlyRoot,
		image:            image,
		imageMetadata:    imageMetadata,
		networkOrder:     networkOrder,
		hostName:         hostName,
		process:          process,
		state:            state,
		placementStatus:  ContainerPlacementStatusPending,
		serialNumber:     serialNumber,
	}
}

func NewContainerFromDB(
	cpuQuotaUs uint32,
	cpuPeriodUs uint32,
	memoryLimitBytes uint64,
	readonlyRoot bool,
	image string,
	imageMetadata string,
	networkOrder []uuid.UUID,
	hostName string,
	process *ContainerProcess,
	state types.ContainerState,
	placementStatus ContainerPlacementStatus,
	placementError *string,
	serialNumber string,
	base Base,
) *Container {
	return &Container{
		Base:             base,
		List:             change.NewChanges[ContainerChange](),
		cpuQuotaUs:       cpuQuotaUs,
		cpuPeriodUs:      cpuPeriodUs,
		memoryLimitBytes: memoryLimitBytes,
		readonlyRoot:     readonlyRoot,
		image:            image,
		imageMetadata:    imageMetadata,
		networkOrder:     networkOrder,
		hostName:         hostName,
		process:          process,
		state:            state,
		placementStatus:  placementStatus,
		placementError:   placementError,
		serialNumber:     serialNumber,
	}
}

func (c *Container) GetCPUQuotaUs() uint32 {
	return c.cpuQuotaUs
}

func (c *Container) GetCPUPeriodUs() uint32 {
	return c.cpuPeriodUs
}

func (c *Container) GetMemoryLimitBytes() uint64 {
	return c.memoryLimitBytes
}

func (c *Container) GetReadonlyRoot() bool {
	return c.readonlyRoot
}

func (c *Container) GetImage() string {
	return c.image
}

func (c *Container) GetImageMetadata() string {
	return c.imageMetadata
}

func (c *Container) GetNetworkOrder() []uuid.UUID {
	return c.networkOrder
}

func (c *Container) GetHostName() string {
	return c.hostName
}

func (c *Container) GetSerialNumber() string {
	return c.serialNumber
}

func (c *Container) GetProcess() *ContainerProcess {
	return c.process
}

func (c *Container) GetState() types.ContainerState {
	return c.state
}

func (c *Container) SetState(newState types.ContainerState) {
	if newState == c.state {
		return
	}

	c.state = newState
	c.TrackChange(ContainerStatusChange)
}

func (c *Container) GetPlacementStatus() ContainerPlacementStatus {
	return c.placementStatus
}

func (c *Container) GetPlacementError() *string {
	return c.placementError
}

func (c *Container) SetPlacementStatus(status ContainerPlacementStatus, placementError *string) {
	c.placementStatus = status
	c.placementError = placementError
	c.TrackChange(ContainerPlacementStatusChange)
}

var ErrContainerNotFound = errors.New("container not found")

var (
	ErrContainerIDTaken = errors.New("a container with this id already exists")
	ErrContainerInUse   = errors.New("the container still has network adapters")
)
