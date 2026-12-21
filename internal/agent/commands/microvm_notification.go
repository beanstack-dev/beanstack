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

type NotifyAboutMicroVMManagerRestartCommand struct{}

type NotifyAboutMicroVMManagerRestartResult struct{}

type NotifyAboutMicroVMManagerRestartHandler struct {
	dbFactory  db.Factory
	reconciler reconciler.Reconciler
}

func NewNotifyAboutMicroVMManagerRestartHandler(dbFactory db.Factory, reconciler reconciler.Reconciler) *NotifyAboutMicroVMManagerRestartHandler {
	return &NotifyAboutMicroVMManagerRestartHandler{
		dbFactory:  dbFactory,
		reconciler: reconciler,
	}
}

func (h *NotifyAboutMicroVMManagerRestartHandler) Handle(ctx context.Context, _ NotifyAboutMicroVMManagerRestartCommand) (NotifyAboutMicroVMManagerRestartResult, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return NotifyAboutMicroVMManagerRestartResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instances, err := dbContext.MicroVms().List(ctx, repositories.NewMicroVMFilter())
	if err != nil {
		return NotifyAboutMicroVMManagerRestartResult{}, fmt.Errorf("getting microvms: %w", err)
	}

	for _, instance := range instances {
		h.reconciler.CreateMicroVM(ctx, instance.GetID(), false)
	}

	return NotifyAboutMicroVMManagerRestartResult{}, nil
}

type NotifyMicroVMStartedCommand struct {
	ID              uuid.UUID
	UnixTimestampMs uint64
}

type NotifyMicroVMStartedResult struct{}

type NotifyMicroVMStartedHandler struct {
	dbFactory   db.Factory
	eventFanout fanout.Fanout[*types.Event]
}

func NewNotifyMicroVMStartedHandler(dbFactory db.Factory, eventFanout fanout.Fanout[*types.Event]) *NotifyMicroVMStartedHandler {
	return &NotifyMicroVMStartedHandler{
		dbFactory:   dbFactory,
		eventFanout: eventFanout,
	}
}

func (h *NotifyMicroVMStartedHandler) Handle(ctx context.Context, command NotifyMicroVMStartedCommand) (NotifyMicroVMStartedResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", command.ID))

	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return NotifyMicroVMStartedResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.MicroVms().Find(ctx, command.ID)
	if err != nil {
		return NotifyMicroVMStartedResult{}, fmt.Errorf("finding microvm: %w", err)
	}

	instance.SetState(sharedTypes.MicroVMStateRunning)
	dbContext.MicroVms().Update(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return NotifyMicroVMStartedResult{}, fmt.Errorf("saving changes: %w", err)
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

	return NotifyMicroVMStartedResult{}, nil
}

type NotifyMicroVMStoppedCommand struct {
	ID              uuid.UUID
	UnixTimestampMs uint64
	GuestInitiated  bool
}

type NotifyMicroVMStoppedResult struct{}

type NotifyMicroVMStoppedHandler struct {
	dbFactory   db.Factory
	eventFanout fanout.Fanout[*types.Event]
}

func NewNotifyMicroVMStoppedHandler(dbFactory db.Factory, eventFanout fanout.Fanout[*types.Event]) *NotifyMicroVMStoppedHandler {
	return &NotifyMicroVMStoppedHandler{
		dbFactory:   dbFactory,
		eventFanout: eventFanout,
	}
}

func (h *NotifyMicroVMStoppedHandler) Handle(ctx context.Context, command NotifyMicroVMStoppedCommand) (NotifyMicroVMStoppedResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", command.ID))

	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return NotifyMicroVMStoppedResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.MicroVms().Find(ctx, command.ID)
	if err != nil {
		return NotifyMicroVMStoppedResult{}, fmt.Errorf("finding microvm: %w", err)
	}

	instance.SetState(sharedTypes.MicroVMStateStopped)
	dbContext.MicroVms().Update(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return NotifyMicroVMStoppedResult{}, fmt.Errorf("saving changes: %w", err)
	}

	h.eventFanout.Publish(&types.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: command.UnixTimestampMs,
		Kind: &types.Event_InstanceEvent{
			InstanceEvent: &types.InstanceEvent{
				InstanceId: command.ID.String(),
				Kind: &types.InstanceEvent_StoppedEvent{
					StoppedEvent: &types.InstanceStoppedEvent{
						GuestInitiated: command.GuestInitiated,
					},
				},
			},
		},
	})

	return NotifyMicroVMStoppedResult{}, nil
}

type NotifyMicroVMRestartedCommand struct {
	ID              uuid.UUID
	UnixTimestampMs uint64
	GuestInitiated  bool
}

type NotifyMicroVMRestartedResult struct{}

type NotifyMicroVMRestartedHandler struct {
	dbFactory   db.Factory
	eventFanout fanout.Fanout[*types.Event]
}

func NewNotifyMicroVMRestartedHandler(dbFactory db.Factory, eventFanout fanout.Fanout[*types.Event]) *NotifyMicroVMRestartedHandler {
	return &NotifyMicroVMRestartedHandler{
		dbFactory:   dbFactory,
		eventFanout: eventFanout,
	}
}

func (h *NotifyMicroVMRestartedHandler) Handle(ctx context.Context, command NotifyMicroVMRestartedCommand) (NotifyMicroVMRestartedResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", command.ID))

	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return NotifyMicroVMRestartedResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.MicroVms().Find(ctx, command.ID)
	if err != nil {
		return NotifyMicroVMRestartedResult{}, fmt.Errorf("finding microvm: %w", err)
	}

	instance.SetState(sharedTypes.MicroVMStateRunning)
	dbContext.MicroVms().Update(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return NotifyMicroVMRestartedResult{}, fmt.Errorf("saving changes: %w", err)
	}

	h.eventFanout.Publish(&types.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: command.UnixTimestampMs,
		Kind: &types.Event_InstanceEvent{
			InstanceEvent: &types.InstanceEvent{
				InstanceId: command.ID.String(),
				Kind: &types.InstanceEvent_RestartedEvent{
					RestartedEvent: &types.InstanceRestartedEvent{
						GuestInitiated: command.GuestInitiated,
					},
				},
			},
		},
	})

	return NotifyMicroVMRestartedResult{}, nil
}
