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

type InstanceCreatedEvent struct {
	InstanceId uuid.UUID
}

type InstanceStartedEvent struct {
	InstanceId uuid.UUID
}

type InstanceStoppedEvent struct {
	InstanceId uuid.UUID
}

type InstanceRestartedEvent struct {
	InstanceId uuid.UUID
}

type InstanceDeletedEvent struct {
	InstanceId uuid.UUID
}

type InstancePlacedEvent struct {
	InstanceId uuid.UUID
}

type InstancePlacementFailedEvent struct {
	InstanceId uuid.UUID
	Error      string
}

func handleInstanceCreated(ctx context.Context, event InstanceCreatedEvent) (any, error) {
	// TODO: record that the instance is created
	return nil, nil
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

func handleInstanceDeleted(ctx context.Context, event InstanceDeletedEvent) (any, error) {
	// TODO: release instance allocation in db? or just mark it as deleted and wait for something to pick it up?
	return nil, nil
}

func handleInstancePlaced(ctx context.Context, event InstancePlacedEvent) (any, error) {
	return nil, applyPlacementResult(ctx, event.InstanceId, "placed", nil)
}

func handleInstancePlacementFailed(ctx context.Context, event InstancePlacementFailedEvent) (any, error) {
	return nil, applyPlacementResult(ctx, event.InstanceId, "failed", &event.Error)
}

func applyPlacementResult(ctx context.Context, instanceId uuid.UUID, status string, placementError *string) error {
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

	instance.SetReservationStatus(status)
	if placementError != nil {
		instance.SetReservationError(placementError)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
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
	instance.SetCurrentState(state)
	dbContext.Instances().Update(instance)
	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return fmt.Errorf("saving changes: %w", err)
	}

	return nil
}
