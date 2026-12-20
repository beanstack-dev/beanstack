package events

import (
	"beanstack/api/types"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/serialqueue"
	"context"
	"fmt"
	"sync"

	"codeberg.org/gwenya/go-fanout"
	"github.com/The127/mediatr"
	"github.com/google/uuid"
)

type Handler interface {
	Start()
	Stop()
}

type handler struct {
	eventFanout fanout.Fanout[*types.Event]
	cancel      context.CancelFunc
	mu          sync.Mutex

	mediator mediatr.Mediator
	queue    *serialqueue.Queue
}

func NewHandler(dbFactory db.Factory, reconciler reconciler.Reconciler, eventFanout fanout.Fanout[*types.Event]) Handler {
	m := mediatr.NewMediator()
	instanceHandlers := newInstanceEventHandlers(dbFactory, reconciler)

	mediatr.RegisterHandler(m, instanceHandlers.handleInstanceStarted)
	mediatr.RegisterHandler(m, instanceHandlers.handleInstanceStopped)
	mediatr.RegisterHandler(m, instanceHandlers.handleInstanceRestarted)
	mediatr.RegisterHandler(m, instanceHandlers.handleInstancePlaced)
	mediatr.RegisterHandler(m, instanceHandlers.handleInstancePlacementFailed)

	return &handler{
		eventFanout: eventFanout,
		mediator:    m,
		queue:       serialqueue.New(serialqueue.Options{}),
	}
}

func (h *handler) Start() {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.cancel != nil {
		// already running
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel

	h.queue.Start()

	go h.run(ctx)
}

func (h *handler) Stop() {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.cancel == nil {
		// not running
		return
	}

	h.cancel()
	h.cancel = nil

	h.queue.Stop()
}

func (h *handler) run(ctx context.Context) {
	events := make(chan *types.Event, 16)

	h.eventFanout.Subscribe(events)
	defer h.eventFanout.Unsubscribe(events)

	for {
		select {
		case evt := <-events:
			key, ok := eventKey(evt)
			if !ok {
				continue
			}

			h.queue.Submit(key, func() {
				h.handle(ctx, evt)
			})
		case <-ctx.Done():
			return
		}
	}
}

func (h *handler) handle(ctx context.Context, e *types.Event) {
	var err error

	defer func() {
		recovered := recover()
		if recovered != nil {
			if e, ok := recovered.(error); ok {
				err = e
			} else {
				err = fmt.Errorf("panic: %v", recovered)
			}
		}

		if err != nil {
			logging.FromContext(ctx).Errorf("event handler encountered error: %v", err)
		}
	}()

	mappedEvent := mapEvent(e)
	if mappedEvent == nil {
		return
	}

	_, err = mediatr.Send[any](ctx, h.mediator, mappedEvent)
}

func eventKey(e *types.Event) (uuid.UUID, bool) {
	switch kind := e.Kind.(type) {
	case *types.Event_InstanceEvent:
		id, err := uuid.Parse(kind.InstanceEvent.GetInstanceId())
		if err != nil {
			return uuid.UUID{}, false
		}

		return id, true

	default:
		return uuid.UUID{}, false
	}
}

func mapEvent(e *types.Event) any {
	switch kind := e.Kind.(type) {
	case *types.Event_InstanceEvent:
		instanceID, err := uuid.Parse(kind.InstanceEvent.GetInstanceId())
		if err != nil {
			logging.Logger.Warnf("dropping instance event with unparsable instance id %q", kind.InstanceEvent.GetInstanceId())
			return nil
		}

		switch kind.InstanceEvent.Kind.(type) {
		case *types.InstanceEvent_StartedEvent:
			return InstanceStartedEvent{
				InstanceID: instanceID,
			}
		case *types.InstanceEvent_StoppedEvent:
			return InstanceStoppedEvent{
				InstanceID: instanceID,
			}
		case *types.InstanceEvent_RestartedEvent:
			return InstanceRestartedEvent{
				InstanceID: instanceID,
			}
		case *types.InstanceEvent_PlacedEvent:
			return InstancePlacedEvent{
				InstanceID: instanceID,
			}
		case *types.InstanceEvent_PlacementFailedEvent:
			return InstancePlacementFailedEvent{
				InstanceID: instanceID,
				Error:      kind.InstanceEvent.GetPlacementFailedEvent().GetError(),
			}

		default:
			logging.Logger.Warnf("dropping instance event with unhandled kind %T", kind.InstanceEvent.GetKind())
			return nil
		}

	default:
		logging.Logger.Warnf("dropping event with unhandled kind %T", e.GetKind())
		return nil
	}
}
