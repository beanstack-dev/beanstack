package commands

import (
	"beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/logging"
	sharedTypes "beanstack/internal/shared/types"
	"context"
	"fmt"

	"codeberg.org/gwenya/go-fanout"
	"github.com/google/uuid"
)

type NotifyAboutContainerManagerRestartCommand struct{}

type NotifyAboutContainerManagerRestartResult struct{}

type NotifyAboutContainerManagerRestartHandler struct {
	dbFactory  db.Factory
	reconciler reconciler.Reconciler
}

func NewNotifyAboutContainerManagerRestartHandler(dbFactory db.Factory, reconciler reconciler.Reconciler) *NotifyAboutContainerManagerRestartHandler {
	return &NotifyAboutContainerManagerRestartHandler{
		dbFactory:  dbFactory,
		reconciler: reconciler,
	}
}

func (h *NotifyAboutContainerManagerRestartHandler) Handle(ctx context.Context, _ NotifyAboutContainerManagerRestartCommand) (NotifyAboutContainerManagerRestartResult, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return NotifyAboutContainerManagerRestartResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instances, err := dbContext.Containers().List(ctx, repositories.NewContainerFilter())
	if err != nil {
		return NotifyAboutContainerManagerRestartResult{}, fmt.Errorf("getting containers: %w", err)
	}

	for _, instance := range instances {
		h.reconciler.CreateContainer(ctx, instance.GetID(), false)
	}

	return NotifyAboutContainerManagerRestartResult{}, nil
}

type NotifyContainerStartedCommand struct {
	ID              uuid.UUID
	UnixTimestampMs uint64
}

type NotifyContainerStartedResult struct{}

type NotifyContainerStartedHandler struct {
	dbFactory   db.Factory
	eventFanout fanout.Fanout[*types.Event]
}

func NewNotifyContainerStartedHandler(dbFactory db.Factory, eventFanout fanout.Fanout[*types.Event]) *NotifyContainerStartedHandler {
	return &NotifyContainerStartedHandler{
		dbFactory:   dbFactory,
		eventFanout: eventFanout,
	}
}

func (h *NotifyContainerStartedHandler) Handle(ctx context.Context, command NotifyContainerStartedCommand) (NotifyContainerStartedResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", command.ID))

	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return NotifyContainerStartedResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Containers().Find(ctx, command.ID)
	if err != nil {
		return NotifyContainerStartedResult{}, fmt.Errorf("finding container: %w", err)
	}

	instance.SetState(sharedTypes.ContainerStateRunning)
	dbContext.Containers().Update(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return NotifyContainerStartedResult{}, fmt.Errorf("saving changes: %w", err)
	}

	h.eventFanout.Publish(&types.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: command.UnixTimestampMs,
		Kind: &types.Event_InstanceEvent{
			InstanceEvent: &types.InstanceEvent{
				InstanceId: command.ID.String(),
				Kind: &types.InstanceEvent_StartedEvent{
					StartedEvent: &types.InstanceStartedEvent{},
				},
			},
		},
	})

	return NotifyContainerStartedResult{}, nil
}

type NotifyContainerStoppedCommand struct {
	ID              uuid.UUID
	UnixTimestampMs uint64
}

type NotifyContainerStoppedResult struct{}

type NotifyContainerStoppedHandler struct {
	dbFactory   db.Factory
	eventFanout fanout.Fanout[*types.Event]
}

func NewNotifyContainerStoppedHandler(dbFactory db.Factory, eventFanout fanout.Fanout[*types.Event]) *NotifyContainerStoppedHandler {
	return &NotifyContainerStoppedHandler{
		dbFactory:   dbFactory,
		eventFanout: eventFanout,
	}
}

func (h *NotifyContainerStoppedHandler) Handle(ctx context.Context, command NotifyContainerStoppedCommand) (NotifyContainerStoppedResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", command.ID))

	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return NotifyContainerStoppedResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Containers().Find(ctx, command.ID)
	if err != nil {
		return NotifyContainerStoppedResult{}, fmt.Errorf("finding container: %w", err)
	}

	instance.SetState(sharedTypes.ContainerStateStopped)
	dbContext.Containers().Update(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return NotifyContainerStoppedResult{}, fmt.Errorf("saving changes: %w", err)
	}

	h.eventFanout.Publish(&types.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: command.UnixTimestampMs,
		Kind: &types.Event_InstanceEvent{
			InstanceEvent: &types.InstanceEvent{
				InstanceId: command.ID.String(),
				Kind: &types.InstanceEvent_StoppedEvent{
					StoppedEvent: &types.InstanceStoppedEvent{},
				},
			},
		},
	})

	return NotifyContainerStoppedResult{}, nil
}

type NotifyContainerRestartedCommand struct {
	ID              uuid.UUID
	UnixTimestampMs uint64
}

type NotifyContainerRestartedResult struct{}

type NotifyContainerRestartedHandler struct {
	dbFactory   db.Factory
	eventFanout fanout.Fanout[*types.Event]
}

func NewNotifyContainerRestartedHandler(dbFactory db.Factory, eventFanout fanout.Fanout[*types.Event]) *NotifyContainerRestartedHandler {
	return &NotifyContainerRestartedHandler{
		dbFactory:   dbFactory,
		eventFanout: eventFanout,
	}
}

func (h *NotifyContainerRestartedHandler) Handle(ctx context.Context, command NotifyContainerRestartedCommand) (NotifyContainerRestartedResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", command.ID))

	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return NotifyContainerRestartedResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Containers().Find(ctx, command.ID)
	if err != nil {
		return NotifyContainerRestartedResult{}, fmt.Errorf("finding container: %w", err)
	}

	instance.SetState(sharedTypes.ContainerStateRunning)
	dbContext.Containers().Update(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return NotifyContainerRestartedResult{}, fmt.Errorf("saving changes: %w", err)
	}

	h.eventFanout.Publish(&types.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: command.UnixTimestampMs,
		Kind: &types.Event_InstanceEvent{
			InstanceEvent: &types.InstanceEvent{
				InstanceId: command.ID.String(),
				Kind: &types.InstanceEvent_RestartedEvent{
					RestartedEvent: &types.InstanceRestartedEvent{},
				},
			},
		},
	})

	return NotifyContainerRestartedResult{}, nil
}
