package microvm

import (
	proto "beanstack/api/agent/microvm"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/interceptors"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

//goland:noinspection GoNameStartsWithPackageName
type MicroVmServiceServer struct {
	proto.UnimplementedMicroVmServiceServer
}

func NewMicroVmServiceServer() *MicroVmServiceServer {
	return &MicroVmServiceServer{}
}

func (s *MicroVmServiceServer) NotifyAboutMicroVmManagerRestart(ctx context.Context, _ *proto.MicroVmManagerRestartedRequest) (*proto.MicroVmManagerRestartedResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	containers, err := dbContext.MicroVms().List(ctx, repositories.NewMicroVmFilter())
	if err != nil {
		return nil, fmt.Errorf("getting microvms: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)

	for _, container := range containers {
		r.ReconcileMicroVm(container.GetId())
	}

	return &proto.MicroVmManagerRestartedResponse{}, nil
}
