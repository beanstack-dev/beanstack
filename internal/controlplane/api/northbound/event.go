package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/internal/controlplane/queries"
	"beanstack/internal/shared/interceptors"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/The127/mediatr"
)

type EventServiceServer struct {
	northboundconnect.UnimplementedEventServiceHandler
}

func NewEventServiceServer() *EventServiceServer {
	return &EventServiceServer{}
}

func (s *EventServiceServer) mediator(ctx context.Context) mediatr.Mediator {
	return ioc.GetDependency[mediatr.Mediator](interceptors.GetScope(ctx))
}

func (s *EventServiceServer) Events(ctx context.Context, bss *connect.BidiStream[northbound.EventsRequest, northbound.EventsResponse]) error {
	subscription, err := mediatr.Send[queries.SubscribeEventsResult](ctx, s.mediator(ctx), queries.SubscribeEventsQuery{})
	if err != nil {
		return err
	}

	defer subscription.Unsubscribe()

	for {
		select {
		case <-ctx.Done():
			return nil
		case event := <-subscription.Events:
			err := bss.Send(&northbound.EventsResponse{
				Event: event,
			})
			if err != nil {
				return fmt.Errorf("send failed: %w", err)
			}
		}
	}
}
