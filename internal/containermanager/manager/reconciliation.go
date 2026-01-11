package manager

import (
	"beanstack/oci"
	"context"
	"fmt"

	"github.com/google/uuid"
)

type ReconcileContainerRequest struct {
	Id      uuid.UUID
	ImageId string
}

func (m *manager) ScheduleContainer(request ReconcileContainerRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	activeReconciliation, hasActive := m.activeReconciliations[request.Id]
	if hasActive {
		// TODO: under certain circumstances (e.g. delete, maybe force stop, maybe even others), the active reconciliation should be cancelled and the new one started immediately
		_ = activeReconciliation
		m.scheduledReconciliations[request.Id] = request
	} else {
		ctx, cancel := context.WithCancel(context.Background())
		r := &reconciliation{
			cancel: cancel,
		}

		m.activeReconciliations[request.Id] = r

		go func() {
			// ensure that the context is cleaned up
			defer r.cancel()
			err := m.runReconciliation(ctx, request)
			if err != nil {
				fmt.Printf("reonciliation failed: %v", err)
			}
		}()
	}

	return nil
}

func (m *manager) runReconciliation(ctx context.Context, request ReconcileContainerRequest) error {
	// check if container exists
	runtime := oci.NewRuncRuntime(m.ociRuntimeExecutable)
	_, err := runtime.State(request.Id.String())
	exists := err == nil // we assume it does not exist if our call to state fails

	if !exists {
		return nil
	}

	// if we want to delete it return
	// if we want to create it create it
	// create fs
	// create bundle
	// call ocu runtime
	// if it is already running we might have to update it

	return nil
}

func (m *manager) createComposeFs(ctx context.Context, request ReconcileContainerRequest) error {
	return nil
}
