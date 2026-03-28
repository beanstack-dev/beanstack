package qemu

import (
	proto "beanstack/api/agent/qemu"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/types"
	"context"
	"fmt"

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

	vms, err := dbContext.Vms().List(ctx, repositories.NewVmFilter())
	if err != nil {
		return nil, fmt.Errorf("getting vms: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)

	knownMap := make(map[uuid.UUID]struct{})
	for _, id := range req.KnownVmIds {
		knownMap[uuid.MustParse(id)] = struct{}{}
	}

	for _, vm := range vms {
		id := vm.GetId()
		if _, exists := knownMap[id]; exists {
			r.ModifyVm(id)
		} else {
			r.CreateVm(id, false)
		}
		delete(knownMap, id)
	}

	for _, id := range knownMap {
		// TODO: stop & delete vm?
		_ = id
	}

	return &proto.QemuManagerRestartedResponse{}, nil
}

func (s *QemuServiceServer) NotifyVmStateChange(ctx context.Context, req *proto.NotifyVmStateChangeRequest) (*proto.NotifyVmStateChangeResponse, error) {
	id := uuid.MustParse(req.Id)

	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	vm, err := dbContext.Vms().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("finding vm: %w", err)
	}

	vm.SetState(types.VmState(req.State))

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	// TODO: notify controlplane

	return nil, nil
}
