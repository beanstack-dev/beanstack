package manager

import (
	"beanstack/internal/containermanager/config"
	"context"
	"io"
	"os"
	"sync"

	"github.com/google/uuid"
	"github.com/mdlayher/sdnotify"
)

type Manager interface {
	ScheduleContainer(container ReconcileContainerRequest) error
	StartTerminalServer(containerId uuid.UUID) error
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
	activeReconciliations map[uuid.UUID]*reconciliation
	queuedReconciliations map[uuid.UUID]ReconcileContainerRequest
	knownContainers       map[uuid.UUID]knownContainer

	ociRuntimeExecutable string

	ociImageStorageDirectory     string
	ociContainerStorageDirectory string
	ociRuntimeStorageDirectory   string

	terminalServerExecutablePath string
	terminalServerAgentApi       string

	sdNotifier *sdnotify.Notifier

	mu sync.RWMutex
}

type reconciliation struct {
	cancel context.CancelFunc
}

var Instance Manager

func Init(config config.Config, sdNotifier *sdnotify.Notifier) error {
	Instance = &manager{
		activeReconciliations: make(map[uuid.UUID]*reconciliation),
		queuedReconciliations: make(map[uuid.UUID]ReconcileContainerRequest),
		knownContainers:       make(map[uuid.UUID]knownContainer),

		ociImageStorageDirectory:     config.OciImageStorageDirectory,
		ociContainerStorageDirectory: config.OciContainerStorageDirectory,
		ociRuntimeStorageDirectory:   config.OciRuntimeStorageDirectory,

		ociRuntimeExecutable: config.OciRuntimeExecutable,

		terminalServerAgentApi:       config.TerminalServerAgentApi,
		terminalServerExecutablePath: config.TerminalServerExecutablePath,

		sdNotifier: sdNotifier,
	}
	return nil
}
