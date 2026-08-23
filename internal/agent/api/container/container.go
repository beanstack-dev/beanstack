package container

import (
	proto "beanstack/api/agent/container"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/interceptors"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

//goland:noinspection GoNameStartsWithPackageName
type ContainerServiceServer struct {
	proto.UnimplementedContainerServiceServer
}

func NewContainerServiceServer() *ContainerServiceServer {
	return &ContainerServiceServer{}
}

func (s *ContainerServiceServer) NotifyAboutContainerManagerRestart(ctx context.Context, _ *proto.ContainerManagerRestartedRequest) (*proto.ContainerManagerRestartedResponse, error) {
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
		r.CreateContainer(container.GetId(), false)
	}

	return &proto.ContainerManagerRestartedResponse{}, nil
}
