package container

import (
	proto "beanstack/api/agent/container"
	"beanstack/api/agent/container/containerconnect"
	protoTypes "beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/types"
	"context"
	"fmt"

	"codeberg.org/gwenya/go-fanout"
	"connectrpc.com/connect"
	"github.com/google/uuid"
)

//goland:noinspection GoNameStartsWithPackageName
type ContainerServiceServer struct {
	containerconnect.UnimplementedContainerServiceHandler

	dbFactory   db.Factory
	reconciler  reconciler.Reconciler
	eventFanout fanout.Fanout[*protoTypes.Event]
}

func NewContainerServiceServer(dbFactory db.Factory, reconciler reconciler.Reconciler, eventFanout fanout.Fanout[*protoTypes.Event]) *ContainerServiceServer {
	return &ContainerServiceServer{
		dbFactory:   dbFactory,
		reconciler:  reconciler,
		eventFanout: eventFanout,
	}
}

func (s *ContainerServiceServer) NotifyAboutContainerManagerRestart(ctx context.Context, _ *connect.Request[proto.ContainerManagerRestartedRequest]) (*connect.Response[proto.ContainerManagerRestartedResponse], error) {
	dbContext, err := s.dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	containers, err := dbContext.Containers().List(ctx, repositories.NewContainerFilter())
	if err != nil {
		return nil, fmt.Errorf("getting containers: %w", err)
	}

	for _, container := range containers {
		s.reconciler.CreateContainer(ctx, container.GetID(), false)
	}

	return connect.NewResponse(&proto.ContainerManagerRestartedResponse{}), nil
}

func (s *ContainerServiceServer) NotifyContainerStarted(ctx context.Context, req *connect.Request[proto.NotifyContainerStartedRequest]) (*connect.Response[proto.NotifyContainerStartedResponse], error) {
	id, err := uuid.Parse(req.Msg.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", id))

	s.eventFanout.Publish(&protoTypes.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: req.Msg.UnixTimestampMs,
		Kind: &protoTypes.Event_InstanceEvent{
			InstanceEvent: &protoTypes.InstanceEvent{
				InstanceId: req.Msg.Id,
				Kind: &protoTypes.InstanceEvent_StartedEvent{
					StartedEvent: &protoTypes.InstanceStartedEvent{},
				},
			},
		},
	})

	dbContext, err := s.dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	container, err := dbContext.Containers().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("finding container: %w", err)
	}

	container.SetState(types.ContainerStateRunning)
	dbContext.Containers().Update(container)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return connect.NewResponse(&proto.NotifyContainerStartedResponse{}), nil
}

func (s *ContainerServiceServer) NotifyContainerStopped(ctx context.Context, req *connect.Request[proto.NotifyContainerStoppedRequest]) (*connect.Response[proto.NotifyContainerStoppedResponse], error) {
	id, err := uuid.Parse(req.Msg.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", id))

	s.eventFanout.Publish(&protoTypes.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: req.Msg.UnixTimestampMs,
		Kind: &protoTypes.Event_InstanceEvent{
			InstanceEvent: &protoTypes.InstanceEvent{
				InstanceId: req.Msg.Id,
				Kind: &protoTypes.InstanceEvent_StoppedEvent{
					StoppedEvent: &protoTypes.InstanceStoppedEvent{},
				},
			},
		},
	})

	dbContext, err := s.dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	container, err := dbContext.Containers().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("finding container: %w", err)
	}

	container.SetState(types.ContainerStateStopped)
	dbContext.Containers().Update(container)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return connect.NewResponse(&proto.NotifyContainerStoppedResponse{}), nil
}

func (s *ContainerServiceServer) NotifyContainerRestarted(ctx context.Context, req *connect.Request[proto.NotifyContainerRestartedRequest]) (*connect.Response[proto.NotifyContainerRestartedResponse], error) {
	id, err := uuid.Parse(req.Msg.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", id))

	s.eventFanout.Publish(&protoTypes.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: req.Msg.UnixTimestampMs,
		Kind: &protoTypes.Event_InstanceEvent{
			InstanceEvent: &protoTypes.InstanceEvent{
				InstanceId: req.Msg.Id,
				Kind: &protoTypes.InstanceEvent_RestartedEvent{
					RestartedEvent: &protoTypes.InstanceRestartedEvent{},
				},
			},
		},
	})

	dbContext, err := s.dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	container, err := dbContext.Containers().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("finding container: %w", err)
	}

	container.SetState(types.ContainerStateRunning)
	dbContext.Containers().Update(container)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return connect.NewResponse(&proto.NotifyContainerRestartedResponse{}), nil
}
