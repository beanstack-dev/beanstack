package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/internal/controlplane/queries"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/mediatr"
)

type EventServiceServer struct {
	northboundconnect.UnimplementedEventServiceHandler
	mediator mediatr.Mediator
}

func NewEventServiceServer(mediator mediatr.Mediator) *EventServiceServer {
	return &EventServiceServer{mediator: mediator}
}

func (s *EventServiceServer) Events(ctx context.Context, bss *connect.BidiStream[northbound.EventsRequest, northbound.EventsResponse]) error {
	subscription, err := mediatr.Send[queries.SubscribeEventsResult](ctx, s.mediator, queries.SubscribeEventsQuery{})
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
