package queries

import (
	"beanstack/api/types"
	"beanstack/internal/shared/interceptors"
	"context"

	"codeberg.org/gwenya/go-fanout"
	"github.com/The127/ioc"
)

type SubscribeEventsQuery struct{}

type SubscribeEventsResult struct {
	Events      <-chan *types.Event
	Unsubscribe func()
}

func HandleSubscribeEvents(ctx context.Context, _ SubscribeEventsQuery) (SubscribeEventsResult, error) {
	scope := interceptors.GetScope(ctx)
	events := ioc.GetDependency[fanout.Fanout[*types.Event]](scope)

	eventCh := make(chan *types.Event, 8)
	events.Subscribe(eventCh)

	return SubscribeEventsResult{
		Events: eventCh,
		Unsubscribe: func() {
			events.Unsubscribe(eventCh)
		},
	}, nil
}
