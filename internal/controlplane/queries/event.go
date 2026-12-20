package queries

import (
	"beanstack/api/types"
	"context"

	"codeberg.org/gwenya/go-fanout"
)

type SubscribeEventsQuery struct{}

type SubscribeEventsResult struct {
	Events      <-chan *types.Event
	Unsubscribe func()
}

type SubscribeEventsHandler struct {
	eventFanout fanout.Fanout[*types.Event]
}

func NewSubscribeEventsHandler(eventFanout fanout.Fanout[*types.Event]) *SubscribeEventsHandler {
	return &SubscribeEventsHandler{
		eventFanout: eventFanout,
	}
}

func (h *SubscribeEventsHandler) Handle(_ context.Context, _ SubscribeEventsQuery) (SubscribeEventsResult, error) {
	eventCh := make(chan *types.Event, 8)
	h.eventFanout.Subscribe(eventCh)

	return SubscribeEventsResult{
		Events: eventCh,
		Unsubscribe: func() {
			h.eventFanout.Unsubscribe(eventCh)
		},
	}, nil
}
