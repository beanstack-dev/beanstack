package management

import (
	"beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	"beanstack/internal/agent/queries"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/mediatr"
)

type EventServiceServer struct {
	managementconnect.UnimplementedEventServiceHandler
	mediator mediatr.Mediator
}

func NewEventServiceServer(mediator mediatr.Mediator) *EventServiceServer {
	return &EventServiceServer{mediator: mediator}
}

func (s *EventServiceServer) Events(ctx context.Context, bss *connect.BidiStream[management.EventsRequest, management.EventsResponse]) error {
	subscription, err := mediatr.Send[queries.SubscribeEventsResult](ctx, s.mediator, queries.SubscribeEventsQuery{})
	if err != nil {
		return err
	}

	defer subscription.Unsubscribe()

loop:
	for {
		select {
		case <-ctx.Done():
			break loop
		case event := <-subscription.Events:
			err := bss.Send(&management.EventsResponse{
				Event: event,
			})
			if err != nil {
				return fmt.Errorf("send failed: %w", err)
			}
		}
	}

	return fmt.Errorf("context cancelled: %w", ctx.Err())
}
