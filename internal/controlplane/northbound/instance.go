package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

type InstanceServiceServer struct {
	northbound.UnimplementedInstanceServiceServer
}

func NewInstanceServiceServer() *InstanceServiceServer {
	return &InstanceServiceServer{}
}

func (s *InstanceServiceServer) CreateInstance(ctx context.Context, req *northbound.CreateInstanceRequest) (*northbound.CreateInstanceResponse, error) {
	scope := ctx.Value("scope").(*ioc.DependencyProvider)

	dbFactory := ioc.GetDependency[db.Factory](scope)
	_, err := dbFactory.GetTransaction(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting transaction: %w", err)
	}

	_ = repositories.NewNodeFilter().
		WithArch(req.GetArch()).
		WithNodePool(req.GetSchedulingInfo().GetNodePool())

	return &northbound.CreateInstanceResponse{}, nil
}
