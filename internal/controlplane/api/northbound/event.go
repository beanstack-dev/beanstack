package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/shared/interceptors"
	"context"
	"fmt"

	"codeberg.org/gwenya/go-fanout"
	"connectrpc.com/connect"
	"github.com/The127/ioc"
)

type EventServiceServer struct {
	northboundconnect.UnimplementedEventServiceHandler
}

func NewEventServiceServer() *EventServiceServer {
	return &EventServiceServer{}
}

func (s *EventServiceServer) Events(ctx context.Context, bss *connect.BidiStream[northbound.EventsRequest, northbound.EventsResponse]) error {
	scope := interceptors.GetScope(ctx)
	events := ioc.GetDependency[fanout.Fanout[*types.Event]](scope)

	eventCh := make(chan *types.Event, 8)
	events.Subscribe(eventCh)

	defer func() {
		events.Unsubscribe(eventCh)
	}()

	for {
		select {
		case <-ctx.Done():
			return nil
		case event := <-eventCh:
			err := bss.Send(&northbound.EventsResponse{
				Event: event,
			})
			if err != nil {
				return fmt.Errorf("send failed: %w", err)
			}
		}
	}
}
