package queries

import (
	"beanstack/api/types"
	"context"

	"codeberg.org/gwenya/go-fanout"
)

type EventHandlers struct {
	eventFanout fanout.Fanout[*types.Event]
}

func NewEventHandlers(eventFanout fanout.Fanout[*types.Event]) *EventHandlers {
	return &EventHandlers{
		eventFanout: eventFanout,
	}
}

type SubscribeEventsQuery struct{}

type SubscribeEventsResult struct {
	Events      <-chan *types.Event
	Unsubscribe func()
}

func (h *EventHandlers) HandleSubscribeEvents(_ context.Context, _ SubscribeEventsQuery) (SubscribeEventsResult, error) {
	eventCh := make(chan *types.Event, 8)
	h.eventFanout.Subscribe(eventCh)

	return SubscribeEventsResult{
		Events: eventCh,
		Unsubscribe: func() {
			h.eventFanout.Unsubscribe(eventCh)
		},
	}, nil
}
