package qemu

import (
	proto "beanstack/api/agent/qemu"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/interceptors"
	"context"
	"fmt"

	"github.com/The127/ioc"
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

	instances, err := dbContext.Instances().List(ctx, repositories.NewInstanceFilter())
	if err != nil {
		return nil, fmt.Errorf("getting instances: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)

	for _, instance := range instances {
		r.ReconcileVM(instance.GetId())
	}

	return &proto.QemuManagerRestartedResponse{}, nil
}
