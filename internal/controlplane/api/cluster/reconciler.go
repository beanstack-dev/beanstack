package cluster

import (
	"beanstack/api/controlplane/cluster"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/shared/interceptors"
	"context"

	"github.com/The127/ioc"
	"github.com/google/uuid"
)

type ReconcilerServiceServer struct {
	cluster.UnimplementedReconcilerServiceServer
}

func NewReconcilerServiceServer() *ReconcilerServiceServer {
	return &ReconcilerServiceServer{}
}

func (s *ReconcilerServiceServer) ReconcileVm(ctx context.Context, req *cluster.ReconcileVmRequest) (*cluster.ReconcileVmResponse, error) {
	scope := interceptors.GetScope(ctx)
	instanceId := uuid.MustParse(req.InstanceId)

	r := ioc.GetDependency[reconciler.Reconciler](scope)
	r.ReconcileInstance(instanceId)

	return &cluster.ReconcileVmResponse{}, nil
}
