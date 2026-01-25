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

	var user *repositories.ContainerUser
	if req.GetUser() != nil {
		user = repositories.NewContainerUser(
			req.GetUser().GetGid(),
			req.GetUser().GetUid(),
		)
	}

	var process *repositories.ContainerProcess
	if req.GetProcess() != nil {
		var terminal *bool
		if req.GetProcess().GetTerminal() != nil {
			terminal = &req.GetProcess().GetTerminal().Value
		}

		var noNewPrivileges *bool
		if req.GetProcess().GetNoNewPrivileges() != nil {
			noNewPrivileges = &req.GetProcess().GetNoNewPrivileges().Value
		}

		process = repositories.NewContainerProcess(
			req.GetProcess().GetArgs(),
			req.GetProcess().GetCwd(),
			req.GetProcess().GetEnv(),
			terminal,
			noNewPrivileges,
		)
	}

	container := repositories.NewContainer(
		containerId,
		req.GetContainerSpec().GetCpuQuotaUs(),
		req.GetContainerSpec().GetCpuPeriodUs(),
		req.GetContainerSpec().GetMemoryLimitBytes(),
		req.GetReadonlyRoot(),
		req.GetImage(),
		"",
		[]uuid.UUID{},
		req.GetHostname(),
		user,
		process,
		types.ContainerStateRunning,
	)
	dbContext.Containers().Insert(container)

	return nil
}
