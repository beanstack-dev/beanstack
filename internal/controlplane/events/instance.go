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
	InstanceId uuid.UUID
}

type InstanceStoppedEvent struct {
	InstanceId uuid.UUID
}

type InstanceRestartedEvent struct {
	InstanceId uuid.UUID
}

type InstancePlacedEvent struct {
	InstanceId uuid.UUID
}

type InstancePlacementFailedEvent struct {
	InstanceId uuid.UUID
	Error      string
}

func handleInstanceStarted(ctx context.Context, event InstanceStartedEvent) (any, error) {
	return nil, updateInstanceState(ctx, event.InstanceId, repositories.InstanceStateRunning)
}

func handleInstanceStopped(ctx context.Context, event InstanceStoppedEvent) (any, error) {
	return nil, updateInstanceState(ctx, event.InstanceId, repositories.InstanceStateStopped)
}

func handleInstanceRestarted(ctx context.Context, event InstanceRestartedEvent) (any, error) {
	return nil, updateInstanceState(ctx, event.InstanceId, repositories.InstanceStateRunning)
}

func handleInstancePlaced(ctx context.Context, event InstancePlacedEvent) (any, error) {
	return nil, applyPlacementResult(ctx, event.InstanceId, repositories.ReservationStatusPlaced, nil)
}

func handleInstancePlacementFailed(ctx context.Context, event InstancePlacementFailedEvent) (any, error) {
	return nil, applyPlacementResult(ctx, event.InstanceId, repositories.ReservationStatusFailed, &event.Error)
}

func applyPlacementResult(ctx context.Context, instanceId uuid.UUID, status repositories.ReservationStatus, placementError *string) error {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithId(instanceId))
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

func updateInstanceState(ctx context.Context, instanceId uuid.UUID, state repositories.InstanceState) error {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithId(instanceId))
	if err != nil {
		return fmt.Errorf("retrieving instance: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)

	return r.UpdateCurrentState(ctx, instance, state)
}
