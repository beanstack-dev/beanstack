package manager

import (
	rpcTypes "beanstack/api/types"
	"beanstack/internal/containermanager/config"
	"context"
	"os"
	"sync"

	"github.com/The127/go-clock"
	"github.com/google/uuid"
	"github.com/mdlayher/sdnotify"
)

type Manager interface {
	CreateContainer(ctx context.Context, id uuid.UUID, cfg ContainerConfig) (int, error)
	ModifyContainer(id uuid.UUID, spec *rpcTypes.ContainerSpec) error
	StartContainer(ctx context.Context, id uuid.UUID, mounts []VolumeMount) error
	StopContainer(id uuid.UUID) error
	RestartContainer(id uuid.UUID) error
	DeleteContainer(id uuid.UUID) error
	StartTerminalServer(ctx context.Context, containerID uuid.UUID) error
	ListContainerStates() []ContainerStateInfo
}

type ContainerPowerState string

const (
	ContainerPowerUnknown ContainerPowerState = "unknown"
	ContainerPowerStopped ContainerPowerState = "stopped"
	ContainerPowerRunning ContainerPowerState = "running"
	ContainerPowerPaused  ContainerPowerState = "paused"
)

type ContainerStateInfo struct {
	ID    uuid.UUID
	State ContainerPowerState
}

type ContainerConfig struct {
	Image          string
	ImageMetadata  string
	ReadonlyRootFs bool
	ContainerSpec  *rpcTypes.ContainerSpec
	Hostname       string
	Process        *rpcTypes.ContainerProcess
	UIDGidMapBase  uint32
	SerialNumber   string
	Mounts         []VolumeMount
	DNSNameservers []string
}

type VolumeMount struct {
	SourcePath  string
	Destination string
}

type knownContainer struct {
	id   uuid.UUID
	ptmx *drainer
}

type drainer struct {
	f *os.File
}

func newDrainer(f *os.File) *drainer {
	d := &drainer{
		f: f,
	}

	return d
}

func (p *drainer) Close() error {
	return p.f.Close()
}

type manager struct {
	clock           clock.Service
	containers      map[uuid.UUID]ContainerConfig
	knownContainers map[uuid.UUID]knownContainer

	ociRuntimeExecutable string

	ociContainerStorageDirectory string
	ociRuntimeStorageDirectory   string

	terminalServerExecutablePath string
	terminalServerAgentAPI       string

	sdNotifier *sdnotify.Notifier

	eventHandler EventHandler

	mu sync.RWMutex

	containerLocks sync.Map
}

func (m *manager) containerLock(id uuid.UUID) *sync.Mutex {
	actual, _ := m.containerLocks.LoadOrStore(id, &sync.Mutex{})
	return actual.(*sync.Mutex)
}

var Instance Manager

func Init(config config.Config, clk clock.Service, sdNotifier *sdnotify.Notifier, eventHandler EventHandler) error {
	Instance = &manager{
		clock:           clk,
		containers:      make(map[uuid.UUID]ContainerConfig),
		knownContainers: make(map[uuid.UUID]knownContainer),

		ociContainerStorageDirectory: config.OciContainerStorageDirectory,
		ociRuntimeStorageDirectory:   config.OciRuntimeStorageDirectory,

		ociRuntimeExecutable: config.OciRuntimeExecutable,

		terminalServerAgentAPI:       config.TerminalServerAgentAPI,
		terminalServerExecutablePath: config.TerminalServerExecutablePath,

		sdNotifier: sdNotifier,

		eventHandler: eventHandler,
	}

	return nil
}
