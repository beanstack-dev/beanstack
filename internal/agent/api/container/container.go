package container

import (
	proto "beanstack/api/agent/container"
	"beanstack/api/agent/container/containerconnect"
	protoTypes "beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/types"
	"context"
	"fmt"

	"codeberg.org/gwenya/go-fanout"
	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/google/uuid"
)

//goland:noinspection GoNameStartsWithPackageName
type ContainerServiceServer struct {
	containerconnect.UnimplementedContainerServiceHandler
}

func NewContainerServiceServer() *ContainerServiceServer {
	return &ContainerServiceServer{}
}

func (s *ContainerServiceServer) NotifyAboutContainerManagerRestart(ctx context.Context, _ *connect.Request[proto.ContainerManagerRestartedRequest]) (*connect.Response[proto.ContainerManagerRestartedResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	containers, err := dbContext.Containers().List(ctx, repositories.NewContainerFilter())
	if err != nil {
		return nil, fmt.Errorf("getting containers: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)

	for _, container := range containers {
		r.CreateContainer(ctx, container.GetID(), false)
	}

	return connect.NewResponse(&proto.ContainerManagerRestartedResponse{}), nil
}

func (s *ContainerServiceServer) NotifyContainerStarted(ctx context.Context, req *connect.Request[proto.NotifyContainerStartedRequest]) (*connect.Response[proto.NotifyContainerStartedResponse], error) {
	id, err := uuid.Parse(req.Msg.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", id))

	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)
	events := ioc.GetDependency[fanout.Fanout[*protoTypes.Event]](scope)

	events.Publish(&protoTypes.Event{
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

	dbContext, err := dbFactory.NewDbContext(ctx)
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

	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)
	events := ioc.GetDependency[fanout.Fanout[*protoTypes.Event]](scope)

	events.Publish(&protoTypes.Event{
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

	dbContext, err := dbFactory.NewDbContext(ctx)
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

	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)
	events := ioc.GetDependency[fanout.Fanout[*protoTypes.Event]](scope)

	events.Publish(&protoTypes.Event{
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

	dbContext, err := dbFactory.NewDbContext(ctx)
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
