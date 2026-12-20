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

type NotifyAboutQemuManagerRestartCommand struct {
	KnownVMIDs []uuid.UUID
}

type NotifyAboutQemuManagerRestartResult struct{}

type NotifyAboutQemuManagerRestartHandler struct {
	dbFactory  db.Factory
	reconciler reconciler.Reconciler
}

func NewNotifyAboutQemuManagerRestartHandler(dbFactory db.Factory, reconciler reconciler.Reconciler) *NotifyAboutQemuManagerRestartHandler {
	return &NotifyAboutQemuManagerRestartHandler{
		dbFactory:  dbFactory,
		reconciler: reconciler,
	}
}

func (h *NotifyAboutQemuManagerRestartHandler) Handle(ctx context.Context, command NotifyAboutQemuManagerRestartCommand) (NotifyAboutQemuManagerRestartResult, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return NotifyAboutQemuManagerRestartResult{}, fmt.Errorf("creating db context: %w", err)
	}

	vms, err := dbContext.Vms().List(ctx, repositories.NewVMFilter())
	if err != nil {
		return NotifyAboutQemuManagerRestartResult{}, fmt.Errorf("getting vms: %w", err)
	}

	knownMap := make(map[uuid.UUID]struct{})

	for _, id := range command.KnownVMIDs {
		knownMap[id] = struct{}{}
	}

	for _, vm := range vms {
		id := vm.GetID()
		if _, exists := knownMap[id]; exists {
			h.reconciler.ModifyVM(ctx, id)
		} else {
			h.reconciler.CreateVM(ctx, id, false)
		}

		delete(knownMap, id)
	}

	return NotifyAboutQemuManagerRestartResult{}, nil
}

type NotifyVMStartedCommand struct {
	ID              uuid.UUID
	UnixTimestampMs uint64
}

type NotifyVMStartedResult struct{}

type NotifyVMStartedHandler struct {
	dbFactory   db.Factory
	eventFanout fanout.Fanout[*types.Event]
}

func NewNotifyVMStartedHandler(dbFactory db.Factory, eventFanout fanout.Fanout[*types.Event]) *NotifyVMStartedHandler {
	return &NotifyVMStartedHandler{
		dbFactory:   dbFactory,
		eventFanout: eventFanout,
	}
}

func (h *NotifyVMStartedHandler) Handle(ctx context.Context, command NotifyVMStartedCommand) (NotifyVMStartedResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", command.ID))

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

	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return NotifyVMStartedResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Vms().Find(ctx, command.ID)
	if err != nil {
		return NotifyVMStartedResult{}, fmt.Errorf("finding vm: %w", err)
	}

	instance.SetState(sharedTypes.VMStateRunning)
	dbContext.Vms().Update(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return NotifyVMStartedResult{}, fmt.Errorf("saving changes: %w", err)
	}

	return NotifyVMStartedResult{}, nil
}

type NotifyVMStoppedCommand struct {
	ID              uuid.UUID
	UnixTimestampMs uint64
	GuestInitiated  bool
}

type NotifyVMStoppedResult struct{}

type NotifyVMStoppedHandler struct {
	dbFactory   db.Factory
	eventFanout fanout.Fanout[*types.Event]
}

func NewNotifyVMStoppedHandler(dbFactory db.Factory, eventFanout fanout.Fanout[*types.Event]) *NotifyVMStoppedHandler {
	return &NotifyVMStoppedHandler{
		dbFactory:   dbFactory,
		eventFanout: eventFanout,
	}
}

func (h *NotifyVMStoppedHandler) Handle(ctx context.Context, command NotifyVMStoppedCommand) (NotifyVMStoppedResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", command.ID))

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

	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return NotifyVMStoppedResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Vms().Find(ctx, command.ID)
	if err != nil {
		return NotifyVMStoppedResult{}, fmt.Errorf("finding vm: %w", err)
	}

	instance.SetState(sharedTypes.VMStateStopped)
	dbContext.Vms().Update(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return NotifyVMStoppedResult{}, fmt.Errorf("saving changes: %w", err)
	}

	return NotifyVMStoppedResult{}, nil
}

type NotifyVMRestartedCommand struct {
	ID              uuid.UUID
	UnixTimestampMs uint64
	GuestInitiated  bool
}

type NotifyVMRestartedResult struct{}

type NotifyVMRestartedHandler struct {
	dbFactory   db.Factory
	eventFanout fanout.Fanout[*types.Event]
}

func NewNotifyVMRestartedHandler(dbFactory db.Factory, eventFanout fanout.Fanout[*types.Event]) *NotifyVMRestartedHandler {
	return &NotifyVMRestartedHandler{
		dbFactory:   dbFactory,
		eventFanout: eventFanout,
	}
}

func (h *NotifyVMRestartedHandler) Handle(ctx context.Context, command NotifyVMRestartedCommand) (NotifyVMRestartedResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", command.ID))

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

	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return NotifyVMRestartedResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Vms().Find(ctx, command.ID)
	if err != nil {
		return NotifyVMRestartedResult{}, fmt.Errorf("finding vm: %w", err)
	}

	instance.SetState(sharedTypes.VMStateRunning)
	dbContext.Vms().Update(instance)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return NotifyVMRestartedResult{}, fmt.Errorf("saving changes: %w", err)
	}

	return NotifyVMRestartedResult{}, nil
}
