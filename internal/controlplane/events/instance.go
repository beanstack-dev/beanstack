package events

import (
	"beanstack/internal/controlplane/db"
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
type InstanceDeletedEvent struct {
	InstanceId uuid.UUID
}

func handleInstanceCreated(ctx context.Context, event InstanceCreatedEvent) (any, error) {
	return nil, updateInstanceState(ctx, event.InstanceId, repositories.InstanceStateRunning) // TODO: should be created actually or something, or maybe just stopped? depends on whether it is auto-started or not...
}

func handleInstanceStarted(ctx context.Context, event InstanceStartedEvent) (any, error) {
	return nil, updateInstanceState(ctx, event.InstanceId, repositories.InstanceStateRunning)
}

func handleInstanceStopped(ctx context.Context, event InstanceStoppedEvent) (any, error) {
	return nil, updateInstanceState(ctx, event.InstanceId, repositories.InstanceStateStopped)
}

func handleInstanceDeleted(ctx context.Context, event InstanceDeletedEvent) (any, error) {
	// TODO: release instance allocation in db? or just mark it as deleted and wait for something to pick it up?
	return nil, nil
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
	instance.SetCurrentState(state) // TODO: should be created actually or something, or maybe just stopped? depends on whether it is auto-started or not...
	dbContext.Instances().Update(instance)
	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return fmt.Errorf("saving changes: %w", err)
	}

	return nil
}
