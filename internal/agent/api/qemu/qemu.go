package qemu

import (
	proto "beanstack/api/agent/qemu"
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
type QemuServiceServer struct {
	proto.UnimplementedQemuServiceServer
}

func NewQemuServiceServer() *QemuServiceServer {
	return &QemuServiceServer{}
}

func (s *QemuServiceServer) NotifyAboutQemuManagerRestart(ctx context.Context, req *proto.QemuManagerRestartedRequest) (*proto.QemuManagerRestartedResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	vms, err := dbContext.Vms().List(ctx, repositories.NewVMFilter())
	if err != nil {
		return nil, fmt.Errorf("getting vms: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)

	knownMap := make(map[uuid.UUID]struct{})

	for _, raw := range req.KnownVmIds {
		id, err := uuid.Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid known vm id %q: %w", raw, err)
		}

		knownMap[id] = struct{}{}
	}

	for _, vm := range vms {
		id := vm.GetID()
		if _, exists := knownMap[id]; exists {
			r.ModifyVM(id)
		} else {
			r.CreateVM(id, false)
		}

		delete(knownMap, id)
	}

	for _, id := range knownMap {
		// TODO: stop & delete vm?
		_ = id
	}

	return &proto.QemuManagerRestartedResponse{}, nil
}

func (s *QemuServiceServer) NotifyVMStarted(ctx context.Context, req *proto.NotifyVMStartedRequest) (*proto.NotifyVMStartedResponse, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", id))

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

	vm, err := dbContext.Vms().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("finding vm: %w", err)
	}

	vm.SetState(types.VMStateRunning)
	dbContext.Vms().Update(vm)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return nil, nil
}

func (s *QemuServiceServer) NotifyVMStopped(ctx context.Context, req *proto.NotifyVMStoppedRequest) (*proto.NotifyVMStoppedResponse, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", id))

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

	vm, err := dbContext.Vms().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("finding vm: %w", err)
	}

	vm.SetState(types.VMStateStopped)
	dbContext.Vms().Update(vm)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return nil, nil
}

func (s *QemuServiceServer) NotifyVMRestarted(ctx context.Context, req *proto.NotifyVMRestartedRequest) (*proto.NotifyVMRestartedResponse, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Id, err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", id))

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

	vm, err := dbContext.Vms().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("finding vm: %w", err)
	}

	vm.SetState(types.VMStateRunning)
	dbContext.Vms().Update(vm)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return nil, nil
}
