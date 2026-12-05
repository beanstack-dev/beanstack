package manager

import (
	rpcTypes "beanstack/api/types"
	"beanstack/internal/containermanager/config"
	"io"
	"os"
	"sync"

	"github.com/google/uuid"
	"github.com/mdlayher/sdnotify"
)

type Manager interface {
	CreateContainer(id uuid.UUID, cfg ContainerConfig) (int, error)
	ModifyContainer(id uuid.UUID, spec *rpcTypes.ContainerSpec) error
	StartContainer(id uuid.UUID, mounts []VolumeMount) error
	StopContainer(id uuid.UUID) error
	RestartContainer(id uuid.UUID) error
	DeleteContainer(id uuid.UUID) error
	StartTerminalServer(containerId uuid.UUID) error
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
	Id    uuid.UUID
	State ContainerPowerState
}

type ContainerConfig struct {
	Image          string
	ImageMetadata  string
	ReadonlyRootFs bool
	ContainerSpec  *rpcTypes.ContainerSpec
	Hostname       string
	Process        *rpcTypes.ContainerProcess
	UidGidMapBase  uint32
	SerialNumber   string
	Mounts         []VolumeMount
	DnsNameservers []string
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
	w io.Writer
	r io.Reader
}

func newDrainer(f *os.File) *drainer {
	d := &drainer{
		f: f,
	}

	/*go func() {
		buf := make([]byte, 1024)
		for {
			n, err := d.f.Read(buf)
			if err != nil {
				continue
			}

			if n > 0 {
				_, err = d.w.Write(buf[:n])
				if err != nil {
					continue
				}
			}
		}
	}()*/

	return d
}

func (p *drainer) Close() error {
	return p.f.Close()
}

func (p *drainer) attach(readWriter io.ReadWriter) {
	p.w = readWriter
	p.r = readWriter
}

func (p *drainer) detach() {
	p.w = io.Discard
	p.r = nil
}

type manager struct {
	containers      map[uuid.UUID]ContainerConfig
	knownContainers map[uuid.UUID]knownContainer

	ociRuntimeExecutable string

	ociContainerStorageDirectory string
	ociRuntimeStorageDirectory   string

	terminalServerExecutablePath string
	terminalServerAgentApi       string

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

func Init(config config.Config, sdNotifier *sdnotify.Notifier, eventHandler EventHandler) error {
	Instance = &manager{
		containers:      make(map[uuid.UUID]ContainerConfig),
		knownContainers: make(map[uuid.UUID]knownContainer),

		ociContainerStorageDirectory: config.OciContainerStorageDirectory,
		ociRuntimeStorageDirectory:   config.OciRuntimeStorageDirectory,

		ociRuntimeExecutable: config.OciRuntimeExecutable,

		terminalServerAgentApi:       config.TerminalServerAgentApi,
		terminalServerExecutablePath: config.TerminalServerExecutablePath,

		sdNotifier: sdNotifier,

		eventHandler: eventHandler,
	}

	return nil
}
