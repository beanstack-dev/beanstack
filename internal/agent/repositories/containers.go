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

type ContainerUser struct {
	uid uint32
	gid uint32
}

func NewContainerUser(uid uint32, gid uint32) ContainerUser {
	return ContainerUser{
		uid: uid,
		gid: gid,
	}
}

func (u ContainerUser) GetUid() uint32 {
	return u.uid
}

func (u ContainerUser) GetGid() uint32 {
	return u.gid
}

type ContainerProcess struct {
	args            []string
	cwd             string
	env             map[string]string
	terminal        bool
	noNewPrivileges bool
}

func NewContainerProcess(args []string, cwd string, env map[string]string, terminal bool, noNewPrivileges bool) ContainerProcess {
	return ContainerProcess{
		args:            args,
		cwd:             cwd,
		env:             env,
		terminal:        terminal,
		noNewPrivileges: noNewPrivileges,
	}
}

func (p ContainerProcess) GetArgs() []string {
	return p.args
}

func (p ContainerProcess) GetCwd() string {
	return p.cwd
}

func (p ContainerProcess) GetEnv() map[string]string {
	return p.env
}

func (p ContainerProcess) GetTerminal() bool {
	return p.terminal
}

func (p ContainerProcess) GetNoNewPrivileges() bool {
	return p.noNewPrivileges
}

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

	hostName string
	user     ContainerUser
	process  ContainerProcess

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
	hostName string,
	user ContainerUser,
	process ContainerProcess,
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
		hostName:         hostName,
		user:             user,
		process:          process,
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
	hostName string,
	user ContainerUser,
	process ContainerProcess,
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
		hostName:         hostName,
		user:             user,
		process:          process,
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

func (c *Container) GetHostName() string {
	return c.hostName
}

func (c *Container) GetUser() ContainerUser {
	return c.user
}

func (c *Container) GetProcess() ContainerProcess {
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
