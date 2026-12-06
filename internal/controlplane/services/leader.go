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

func (l *LeaderServiceImpl) OnForwardCreateInstance(_ context.Context, msg hub.ForwardCreateInstanceToLeaderMessage) (hub.ForwardCreateInstanceToLeaderResponse, error) {
	r := ioc.GetDependency[reconciler.Reconciler](l.dp)
	r.CreateInstance(msg.ID)

	return hub.ForwardCreateInstanceToLeaderResponse{}, nil
}

func (l *LeaderServiceImpl) OnForwardModifyInstance(_ context.Context, msg hub.ForwardModifyInstanceToLeaderMessage) (hub.ForwardModifyInstanceToLeaderResponse, error) {
	r := ioc.GetDependency[reconciler.Reconciler](l.dp)
	r.ModifyInstance(msg.ID)

	return hub.ForwardModifyInstanceToLeaderResponse{}, nil
}

func (l *LeaderServiceImpl) OnForwardReconcilePool(_ context.Context, msg hub.ForwardReconcilePoolToLeaderMessage) (hub.ForwardReconcilePoolToLeaderResponse, error) {
	r := ioc.GetDependency[reconciler.Reconciler](l.dp)
	r.ReconcilePool(msg.ID)

	return hub.ForwardReconcilePoolToLeaderResponse{}, nil
}

func (l *LeaderServiceImpl) OnForwardReconcileVolume(_ context.Context, msg hub.ForwardReconcileVolumeToLeaderMessage) (hub.ForwardReconcileVolumeToLeaderResponse, error) {
	r := ioc.GetDependency[reconciler.Reconciler](l.dp)
	r.ReconcileVolume(msg.ID)

	return hub.ForwardReconcileVolumeToLeaderResponse{}, nil
}

func (l *LeaderServiceImpl) OnForwardReconcileNetwork(_ context.Context, msg hub.ForwardReconcileNetworkToLeaderMessage) (hub.ForwardReconcileNetworkToLeaderResponse, error) {
	r := ioc.GetDependency[reconciler.Reconciler](l.dp)
	r.ReconcileNetwork(msg.ID)

	return hub.ForwardReconcileNetworkToLeaderResponse{}, nil
}
