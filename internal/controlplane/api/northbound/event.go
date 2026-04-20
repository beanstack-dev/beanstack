package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/types"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/fanout"
	"fmt"

	"github.com/The127/ioc"
	"google.golang.org/grpc"
)

type EventServiceServer struct {
	northbound.UnimplementedEventServiceServer

	events fanout.Fanout[*types.Event]
}

func NewEventServiceServer() *EventServiceServer {
	return &EventServiceServer{}
}

func (s *EventServiceServer) Events(bss grpc.BidiStreamingServer[northbound.EventsRequest, northbound.EventsResponse]) error {
	ctx := bss.Context()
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
			err := bss.Send(&northbound.EventsResponse{
				Event: event,
			})
			if err != nil {
				return fmt.Errorf("send failed: %w", err)
			}
		}
	}

	return fmt.Errorf("context cancelled: %w", ctx.Err())
}
