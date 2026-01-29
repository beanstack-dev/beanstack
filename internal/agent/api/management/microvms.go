package management

import (
	proto "beanstack/api/agent/management"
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

type MicroVmServiceServer struct {
	proto.UnimplementedMicroVmServiceServer
}

func NewMicroVmServiceServer() *MicroVmServiceServer {
	return &MicroVmServiceServer{}
}

func (s *MicroVmServiceServer) ReconcileMicroVm(ctx context.Context, req *proto.ReconcileMicroVmRequest) (*proto.ReconcileMicroVmResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	microVmId := uuid.MustParse(req.GetMicroVmId())
	microVm, err := dbContext.MicroVms().FirstOrNil(ctx, repositories.NewMicroVmFilter().WithId(microVmId))
	if err != nil {
		return nil, fmt.Errorf("getting microvm: %w", err)
	}

	if microVm == nil {
		err := s.createMicrVm(ctx, dbContext, req)
		if err != nil {
			return nil, fmt.Errorf("creating microvm: %w", err)
		}
	} else {
		// TODO: sync state, networks etc
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.ReconcileMicroVm(microVmId)

	return &proto.ReconcileMicroVmResponse{}, nil
}

func (s *MicroVmServiceServer) createMicrVm(ctx context.Context, dbContext db.Context, req *proto.ReconcileMicroVmRequest) error {
	microVmId := uuid.MustParse(req.GetMicroVmId())

	microVm := repositories.NewMicroVm(
		microVmId,
		req.GetMachineSpec().GetCpuCores(),
		req.GetMachineSpec().GetRamBytes(),
		req.GetMachineSpec().GetDiskBytes(),
		req.GetReadonlyDisk(),
		req.GetImageInfo().GetUrl(),
		req.GetImageInfo().GetDigest(),
		req.GetKernel(),
		types.MicroVmStateRunning,
	)
	dbContext.MicroVms().Insert(microVm)

	return nil
}

func (s *MicroVmServiceServer) OpenSerialConsole(ctx context.Context, req *proto.OpenSerialConsoleRequest) (*proto.OpenSerialConsoleResponse, error) {
	return nil, fmt.Errorf("not implemented")
}
