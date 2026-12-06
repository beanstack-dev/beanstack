package microvm

import (
	proto "beanstack/api/agent/microvm"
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
	"github.com/The127/ioc"
	"github.com/google/uuid"
)

//goland:noinspection GoNameStartsWithPackageName
type MicroVMServiceServer struct {
	proto.UnimplementedMicroVmServiceServer
}

func NewMicroVMServiceServer() *MicroVMServiceServer {
	return &MicroVMServiceServer{}
}

func (s *MicroVMServiceServer) NotifyAboutMicroVMManagerRestart(ctx context.Context, _ *proto.NotifyAboutMicroVMManagerRestartRequest) (*proto.NotifyAboutMicroVMManagerRestartResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	microVms, err := dbContext.MicroVms().List(ctx, repositories.NewMicroVMFilter())
	if err != nil {
		return nil, fmt.Errorf("getting microvms: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)

	for _, microVM := range microVms {
		r.CreateMicroVM(microVM.GetID(), false)
	}

	return &proto.NotifyAboutMicroVMManagerRestartResponse{}, nil
}

func (s *MicroVMServiceServer) NotifyMicroVMStarted(ctx context.Context, req *proto.NotifyMicroVMStartedRequest) (*proto.NotifyMicroVMStartedResponse, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", id))

	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)
	events := ioc.GetDependency[fanout.Fanout[*protoTypes.Event]](scope)

	events.Publish(&protoTypes.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: req.UnixTimestampMs,
		Kind: &protoTypes.Event_InstanceEvent{
			InstanceEvent: &protoTypes.InstanceEvent{
				InstanceId: req.Id,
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

	microVM, err := dbContext.MicroVms().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("finding microvm: %w", err)
	}

	microVM.SetState(types.MicroVMStateRunning)
	dbContext.MicroVms().Update(microVM)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return nil, nil
}

func (s *MicroVMServiceServer) NotifyMicroVMStopped(ctx context.Context, req *proto.NotifyMicroVMStoppedRequest) (*proto.NotifyMicroVMStoppedResponse, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", id))

	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)
	events := ioc.GetDependency[fanout.Fanout[*protoTypes.Event]](scope)

	events.Publish(&protoTypes.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: req.UnixTimestampMs,
		Kind: &protoTypes.Event_InstanceEvent{
			InstanceEvent: &protoTypes.InstanceEvent{
				InstanceId: req.Id,
				Kind: &protoTypes.InstanceEvent_StoppedEvent{
					StoppedEvent: &protoTypes.InstanceStoppedEvent{
						GuestInitiated: req.Guest,
					},
				},
			},
		},
	})

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	microVM, err := dbContext.MicroVms().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("finding microvm: %w", err)
	}

	microVM.SetState(types.MicroVMStateStopped)
	dbContext.MicroVms().Update(microVM)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return nil, nil
}

func (s *MicroVMServiceServer) NotifyMicroVMRestarted(ctx context.Context, req *proto.NotifyMicroVMRestartedRequest) (*proto.NotifyMicroVMRestartedResponse, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", id))

	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)
	events := ioc.GetDependency[fanout.Fanout[*protoTypes.Event]](scope)

	events.Publish(&protoTypes.Event{
		EventId:         uuid.New().String(),
		UnixTimestampMs: req.UnixTimestampMs,
		Kind: &protoTypes.Event_InstanceEvent{
			InstanceEvent: &protoTypes.InstanceEvent{
				InstanceId: req.Id,
				Kind: &protoTypes.InstanceEvent_RestartedEvent{
					RestartedEvent: &protoTypes.InstanceRestartedEvent{
						GuestInitiated: req.Guest,
					},
				},
			},
		},
	})

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	microVM, err := dbContext.MicroVms().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("finding microvm: %w", err)
	}

	microVM.SetState(types.MicroVMStateRunning)
	dbContext.MicroVms().Update(microVM)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return nil, nil
}
