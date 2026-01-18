package repositories

import (
	"beanstack/internal/shared/types"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type ContainerChange int

const (
	ContainerStatusChange ContainerChange = iota
)

type Container struct {
	Base
	change.List[ContainerChange]

	cpuQuotaUs       uint32
	cpuPeriodUs      uint32
	memoryLimitBytes uint64

	readonlyRoot bool

	imageUrl  string
	imageHash string

	networkOrder []uuid.UUID

	state types.ContainerState
}

func NewContainer(
	id uuid.UUID,
	cpuQuotaUs uint32,
	cpuPeriodUs uint32,
	memoryLimitBytes uint64,
	readonlyRoot bool,
	imageUrl string,
	imageHash string,
	networkOrder []uuid.UUID,
	state types.ContainerState,
) *Container {
	return &Container{
		Base:             NewBaseWithId(id),
		List:             change.NewChanges[ContainerChange](),
		cpuQuotaUs:       cpuQuotaUs,
		cpuPeriodUs:      cpuPeriodUs,
		memoryLimitBytes: memoryLimitBytes,
		readonlyRoot:     readonlyRoot,
		imageUrl:         imageUrl,
		imageHash:        imageHash,
		networkOrder:     networkOrder,
		state:            state,
	}
}

func NewContainerFromDB(
	cpuQuotaUs uint32,
	cpuPeriodUs uint32,
	memoryLimitBytes uint64,
	readonlyRoot bool,
	imageUrl string,
	imageHash string,
	networkOrder []uuid.UUID,
	state types.ContainerState,
	base Base,
) *Container {
	return &Container{
		Base:             base,
		List:             change.NewChanges[ContainerChange](),
		cpuQuotaUs:       cpuQuotaUs,
		cpuPeriodUs:      cpuPeriodUs,
		memoryLimitBytes: memoryLimitBytes,
		readonlyRoot:     readonlyRoot,
		imageUrl:         imageUrl,
		imageHash:        imageHash,
		networkOrder:     networkOrder,
		state:            state,
	}
}

func (c *Container) GetCpuQuotaUs() uint32 {
	return c.cpuQuotaUs
}

func (c *Container) GetCpuPeriodUs() uint32 {
	return c.cpuPeriodUs
}

func (c *Container) GetMemoryLimitBytes() uint64 {
	return c.memoryLimitBytes
}

func (c *Container) GetReadonlyRoot() bool {
	return c.readonlyRoot
}

func (c *Container) GetImageUrl() string {
	return c.imageUrl
}

func (c *Container) GetImageHash() string {
	return c.imageHash
}

func (c *Container) GetNetworkOrder() []uuid.UUID {
	return c.networkOrder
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

type ContainerFilter struct {
	id *uuid.UUID
}

func NewContainerFilter() *ContainerFilter {
	return &ContainerFilter{}
}

func (f *ContainerFilter) clone() *ContainerFilter {
	clone := *f
	return &clone
}

func (f *ContainerFilter) WithId(id uuid.UUID) *ContainerFilter {
	result := f.clone()
	result.id = &id
	return result
}

func (f *ContainerFilter) HasId() bool {
	return f.id != nil
}

func (f *ContainerFilter) GetId() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

var ErrContainerNotFound = errors.New("Container not found")

type ContainerRepository interface {
	Any(ctx context.Context, filter *ContainerFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *ContainerFilter) (*Container, error)
	First(ctx context.Context, filter *ContainerFilter) (*Container, error)
	Find(ctx context.Context, id uuid.UUID) (*Container, error)
	List(ctx context.Context, filter *ContainerFilter) ([]*Container, error)
	Insert(container *Container)
	Update(container *Container)
}
