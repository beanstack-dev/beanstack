package events

import (
	"beanstack/api/types"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"sync"

	"codeberg.org/gwenya/go-fanout"
	"github.com/The127/ioc"
	"github.com/The127/mediatr"
	"github.com/google/uuid"
)

type Handler interface {
	Start()
	Stop()
}

type handler struct {
	dp     *ioc.DependencyProvider
	cancel context.CancelFunc
	mu     sync.Mutex

	mediator mediatr.Mediator
}

func NewHandler(dp *ioc.DependencyProvider) Handler {
	m := mediatr.NewMediator()

	mediatr.RegisterHandler(m, handleInstanceCreated)
	mediatr.RegisterHandler(m, handleInstanceStarted)
	mediatr.RegisterHandler(m, handleInstanceStopped)
	mediatr.RegisterHandler(m, handleInstanceDeleted)
	mediatr.RegisterHandler(m, handleInstancePlaced)
	mediatr.RegisterHandler(m, handleInstancePlacementFailed)

	return &handler{
		dp:       dp,
		mediator: m,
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
}

func (h *handler) run(ctx context.Context) {
	eventFanout := ioc.GetDependency[fanout.Fanout[*types.Event]](h.dp)
	events := make(chan *types.Event, 16)
	eventFanout.Subscribe(events)
	defer eventFanout.Unsubscribe(events)

	for {
		select {
		case evt := <-events:
			go h.handle(ctx, evt)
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

	ctx = context.WithValue(ctx, "scope", h.dp.NewScope())

	mappedEvent := mapEvent(e)
	if mappedEvent == nil {
		return
	}

	_, err = mediatr.Send[any](ctx, h.mediator, mappedEvent)
}

func mapEvent(e *types.Event) any {
	switch kind := e.Kind.(type) {
	case *types.Event_InstanceEvent:
		instanceId := uuid.MustParse(kind.InstanceEvent.InstanceId)
		switch kind.InstanceEvent.Kind.(type) {
		case *types.InstanceEvent_CreatedEvent:
			return InstanceCreatedEvent{
				InstanceId: instanceId,
			}
		case *types.InstanceEvent_StartedEvent:
			return InstanceStartedEvent{
				InstanceId: instanceId,
			}
		case *types.InstanceEvent_StoppedEvent:
			return InstanceStoppedEvent{
				InstanceId: instanceId,
			}
		case *types.InstanceEvent_RestartedEvent:
			return InstanceRestartedEvent{
				InstanceId: instanceId,
			}
		case *types.InstanceEvent_DeletedEvent:
			return InstanceDeletedEvent{
				InstanceId: instanceId,
			}
		case *types.InstanceEvent_PlacedEvent:
			return InstancePlacedEvent{
				InstanceId: instanceId,
			}
		case *types.InstanceEvent_PlacementFailedEvent:
			return InstancePlacementFailedEvent{
				InstanceId: instanceId,
				Error:      kind.InstanceEvent.GetPlacementFailedEvent().GetError(),
			}
		}
	}

	return nil
}
