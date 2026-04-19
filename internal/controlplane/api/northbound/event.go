package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/fanout"
	"fmt"

	"github.com/The127/ioc"
	"github.com/google/uuid"
	"google.golang.org/grpc"
)

type EventServiceServer struct {
	northbound.UnimplementedEventServiceServer

	events fanout.Fanout[*northbound.Event]
}

func NewEventServiceServer() *EventServiceServer {
	return &EventServiceServer{}
}

func (s *EventServiceServer) Events(bss grpc.BidiStreamingServer[northbound.EventsRequest, northbound.EventsResponse]) error {
	ctx := bss.Context()
	scope := interceptors.GetScope(ctx)
	events := ioc.GetDependency[fanout.Fanout[*northbound.Event]](scope)

	eventCh := make(chan *northbound.Event, 8)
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

type BeanstackEvent struct {
	Id        uuid.UUID
	timestamp uint64
}
