package services

import (
	"beanstack/internal/controlplane/hub"
	"beanstack/internal/controlplane/reconciler"
	"context"

	"github.com/The127/ioc"
)

type LeaderServiceImpl struct {
	dp *ioc.DependencyProvider
}

func NewLeaderService(dp *ioc.DependencyProvider) *LeaderServiceImpl {
	return &LeaderServiceImpl{
		dp: dp,
	}
}

func (l *LeaderServiceImpl) OnForwardCreateInstance(ctx context.Context, msg hub.ForwardCreateInstanceToLeaderMessage) (hub.ForwardCreateInstanceToLeaderResponse, error) {
	r := ioc.GetDependency[reconciler.Reconciler](l.dp)
	r.CreateInstance(msg.Id)

	return hub.ForwardCreateInstanceToLeaderResponse{}, nil
}

func (l *LeaderServiceImpl) OnForwardModifyInstance(ctx context.Context, msg hub.ForwardModifyInstanceToLeaderMessage) (hub.ForwardModifyInstanceToLeaderResponse, error) {
	r := ioc.GetDependency[reconciler.Reconciler](l.dp)
	r.ModifyInstance(msg.Id)

	return hub.ForwardModifyInstanceToLeaderResponse{}, nil
}

func (l *LeaderServiceImpl) OnForwardReconcilePool(ctx context.Context, msg hub.ForwardReconcilePoolToLeaderMessage) (hub.ForwardReconcilePoolToLeaderResponse, error) {
	r := ioc.GetDependency[reconciler.Reconciler](l.dp)
	r.ReconcilePool(msg.Id)

	return hub.ForwardReconcilePoolToLeaderResponse{}, nil
}

func (l *LeaderServiceImpl) OnForwardReconcileVolume(ctx context.Context, msg hub.ForwardReconcileVolumeToLeaderMessage) (hub.ForwardReconcileVolumeToLeaderResponse, error) {
	r := ioc.GetDependency[reconciler.Reconciler](l.dp)
	r.ReconcileVolume(msg.Id)

	return hub.ForwardReconcileVolumeToLeaderResponse{}, nil
}

func (l *LeaderServiceImpl) OnForwardReconcileNetwork(ctx context.Context, msg hub.ForwardReconcileNetworkToLeaderMessage) (hub.ForwardReconcileNetworkToLeaderResponse, error) {
	r := ioc.GetDependency[reconciler.Reconciler](l.dp)
	r.ReconcileNetwork(msg.Id)

	return hub.ForwardReconcileNetworkToLeaderResponse{}, nil
}
