package events

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/interceptors"
	"context"
	"fmt"

	"github.com/The127/ioc"
	"github.com/google/uuid"
)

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

func handleInstanceStarted(ctx context.Context, event InstanceStartedEvent) (any, error) {
	return nil, updateInstanceState(ctx, event.InstanceID, repositories.InstanceStateRunning)
}

func handleInstanceStopped(ctx context.Context, event InstanceStoppedEvent) (any, error) {
	return nil, updateInstanceState(ctx, event.InstanceID, repositories.InstanceStateStopped)
}

func handleInstanceRestarted(ctx context.Context, event InstanceRestartedEvent) (any, error) {
	return nil, updateInstanceState(ctx, event.InstanceID, repositories.InstanceStateRunning)
}

func handleInstancePlaced(ctx context.Context, event InstancePlacedEvent) (any, error) {
	return nil, applyPlacementResult(ctx, event.InstanceID, repositories.ReservationStatusPlaced, nil)
}

func handleInstancePlacementFailed(ctx context.Context, event InstancePlacementFailedEvent) (any, error) {
	return nil, applyPlacementResult(ctx, event.InstanceID, repositories.ReservationStatusFailed, &event.Error)
}

func applyPlacementResult(ctx context.Context, instanceID uuid.UUID, status repositories.ReservationStatus, placementError *string) error {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(instanceID))
	if err != nil {
		return fmt.Errorf("retrieving instance: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)

	if status == repositories.ReservationStatusPlaced {
		err = r.PushInstanceNetworks(ctx, instance)
		if err != nil {
			return fmt.Errorf("pushing network config to the instance's node: %w", err)
		}
	}

	instance.SetReservationStatus(status)

	if placementError != nil {
		instance.SetReservationError(placementError)
	}

	return r.UpdateReconciliationState(ctx, instance)
}

func updateInstanceState(ctx context.Context, instanceID uuid.UUID, state repositories.InstanceState) error {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(instanceID))
	if err != nil {
		return fmt.Errorf("retrieving instance: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)

	return r.UpdateCurrentState(ctx, instance, state)
}
