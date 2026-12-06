package management

import (
	"beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	"beanstack/api/types"
	"beanstack/internal/shared/interceptors"
	"context"
	"fmt"

	"codeberg.org/gwenya/go-fanout"
	"connectrpc.com/connect"
	"github.com/The127/ioc"
)

type EventServiceServer struct {
	managementconnect.UnimplementedEventServiceHandler
}

func NewEventServiceServer() *EventServiceServer {
	return &EventServiceServer{}
}

func (s *EventServiceServer) Events(ctx context.Context, bss *connect.BidiStream[management.EventsRequest, management.EventsResponse]) error {
	scope := interceptors.GetScope(ctx)
	events := ioc.GetDependency[fanout.Fanout[*types.Event]](scope)

	eventCh := make(chan *types.Event, 8)
	events.Subscribe(eventCh)

	defer func() {
		events.Unsubscribe(eventCh)
	}()

loop:
	for {
		select {
		case <-ctx.Done():
			break loop
		case event := <-eventCh:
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
