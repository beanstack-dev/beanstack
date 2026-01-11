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

type ContainerServiceServer struct {
	proto.UnimplementedContainerServiceServer
}

func NewContainerServiceServer() *ContainerServiceServer {
	return &ContainerServiceServer{}
}

func (s *ContainerServiceServer) ReconcileContainer(ctx context.Context, req *proto.ReconcileContainerRequest) (*proto.ReconcileContainerResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	containerId := uuid.MustParse(req.GetContainerId())
	container, err := dbContext.Containers().FirstOrNil(ctx, repositories.NewContainerFilter().WithId(containerId))
	if err != nil {
		return nil, fmt.Errorf("getting container: %w", err)
	}

	if container == nil {
		err := s.createContainer(ctx, dbContext, req)
		if err != nil {
			return nil, fmt.Errorf("creating container: %w", err)
		}
	} else {
		// TODO: sync container state, networks etc
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.ReconcileContainer(containerId)

	return nil, nil
}

func (s *ContainerServiceServer) createContainer(ctx context.Context, dbContext db.Context, req *proto.ReconcileContainerRequest) error {
	containerId := uuid.MustParse(req.GetContainerId())

	// TODO: networks
	// TODO: volumes

	container := repositories.NewContainer(
		containerId,
		req.GetContainerSpec().GetCpuQuotaUs(),
		req.GetContainerSpec().GetCpuPeriodUs(),
		req.GetContainerSpec().GetMemoryLimitBytes(),
		req.GetImageInfo().GetUrl(),
		req.GetImageInfo().GetDigest(),
		[]uuid.UUID{},
		types.ContainerStateRunning,
	)
	dbContext.Containers().Insert(container)

	return nil
}
