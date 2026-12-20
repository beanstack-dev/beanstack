package events

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"

	"github.com/google/uuid"
)

type instanceEventHandlers struct {
	dbFactory  db.Factory
	reconciler reconciler.Reconciler
}

func newInstanceEventHandlers(dbFactory db.Factory, reconciler reconciler.Reconciler) *instanceEventHandlers {
	return &instanceEventHandlers{
		dbFactory:  dbFactory,
		reconciler: reconciler,
	}
}

type InstanceStartedEvent struct {
	InstanceID uuid.UUID
}

type InstanceStoppedEvent struct {
	InstanceID uuid.UUID
}

type InstanceRestartedEvent struct {
	InstanceID uuid.UUID
}

type InstancePlacedEvent struct {
	InstanceID uuid.UUID
}

type InstancePlacementFailedEvent struct {
	InstanceID uuid.UUID
	Error      string
}

func (h *instanceEventHandlers) handleInstanceStarted(ctx context.Context, event InstanceStartedEvent) (any, error) {
	return nil, h.updateInstanceState(ctx, event.InstanceID, models.InstanceStateRunning)
}

func (h *instanceEventHandlers) handleInstanceStopped(ctx context.Context, event InstanceStoppedEvent) (any, error) {
	return nil, h.updateInstanceState(ctx, event.InstanceID, models.InstanceStateStopped)
}

func (h *instanceEventHandlers) handleInstanceRestarted(ctx context.Context, event InstanceRestartedEvent) (any, error) {
	return nil, h.updateInstanceState(ctx, event.InstanceID, models.InstanceStateRunning)
}

func (h *instanceEventHandlers) handleInstancePlaced(ctx context.Context, event InstancePlacedEvent) (any, error) {
	return nil, h.applyPlacementResult(ctx, event.InstanceID, models.ReservationStatusPlaced, nil)
}

func (h *instanceEventHandlers) handleInstancePlacementFailed(ctx context.Context, event InstancePlacementFailedEvent) (any, error) {
	return nil, h.applyPlacementResult(ctx, event.InstanceID, models.ReservationStatusFailed, &event.Error)
}

func (h *instanceEventHandlers) applyPlacementResult(ctx context.Context, instanceID uuid.UUID, status models.ReservationStatus, placementError *string) error {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(instanceID))
	if err != nil {
		return fmt.Errorf("retrieving instance: %w", err)
	}

	if status == models.ReservationStatusPlaced {
		err = h.reconciler.PushInstanceNetworks(ctx, instance)
		if err != nil {
			return fmt.Errorf("pushing network config to the instance's node: %w", err)
		}
	}

	instance.SetReservationStatus(status)

	if placementError != nil {
		instance.SetReservationError(placementError)
	}

	return h.reconciler.UpdateReconciliationState(ctx, instance)
}

func (h *instanceEventHandlers) updateInstanceState(ctx context.Context, instanceID uuid.UUID, state models.InstanceState) error {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(instanceID))
	if err != nil {
		return fmt.Errorf("retrieving instance: %w", err)
	}

	return h.reconciler.UpdateCurrentState(ctx, instance, state)
}
