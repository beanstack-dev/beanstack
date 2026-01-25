package manager

import (
	"beanstack/internal/containermanager/config"
	"context"
	"sync"

	"github.com/google/uuid"
	"github.com/mdlayher/sdnotify"
	"github.com/opencontainers/runtime-spec/specs-go"
)

type Manager interface {
	ScheduleContainer(container ReconcileContainerRequest) error
}

type manager struct {
	activeReconciliations map[uuid.UUID]*reconciliation
	queuedReconciliations map[uuid.UUID]ReconcileContainerRequest

	ociRuntimeExecutable string

	ociImageStorageDirectory     string
	ociContainerStorageDirectory string
	ociRuntimeStorageDirectory   string

	sdNotifier *sdnotify.Notifier

	mu sync.RWMutex
}

func (m *manager) applyBundleOverrides(spec *specs.Spec, request ReconcileContainerRequest) {
	if request.Hostname != "" {
		spec.Hostname = request.Hostname
	}

	if request.User != nil {
		spec.Process.User.UID = request.User.Uid
		spec.Process.User.GID = request.User.Gid
	}

	if request.Process != nil {
		if len(request.Process.Args) > 0 {
			spec.Process.Args = request.Process.Args
		}

		if request.Process.Cwd != "" {
			spec.Process.Cwd = request.Process.Cwd
		}

		if len(request.Process.Env) > 0 {
			var envStrings []string
			for k, v := range request.Process.Env {
				envStrings = append(envStrings, k+"="+v)
			}
			spec.Process.Env = envStrings
		}

		if request.Process.Terminal != nil {
			spec.Process.Terminal = *request.Process.Terminal
		}

		if request.Process.NoNewPrivileges != nil {
			spec.Process.NoNewPrivileges = *request.Process.NoNewPrivileges
		}
	}
}

type reconciliation struct {
	cancel context.CancelFunc
}

var Instance Manager

func Init(config config.Config, sdNotifier *sdnotify.Notifier) error {
	Instance = &manager{
		activeReconciliations: make(map[uuid.UUID]*reconciliation),
		queuedReconciliations: make(map[uuid.UUID]ReconcileContainerRequest),

		ociImageStorageDirectory:     config.OciImageStorageDirectory,
		ociContainerStorageDirectory: config.OciContainerStorageDirectory,
		ociRuntimeStorageDirectory:   config.OciRuntimeStorageDirectory,

		ociRuntimeExecutable: config.OciRuntimeExecutable,

		sdNotifier: sdNotifier,
	}
	return nil
}
