package services

import (
	"beanstack/internal/controlplane/hub"
	"beanstack/internal/controlplane/reconciler"
	"context"
)

type LeaderServiceImpl struct {
	reconciler reconciler.Reconciler
}

func NewLeaderService(reconciler reconciler.Reconciler) *LeaderServiceImpl {
	return &LeaderServiceImpl{
		reconciler: reconciler,
	}
}

func (l *LeaderServiceImpl) OnForwardCreateInstance(ctx context.Context, msg hub.ForwardCreateInstanceToLeaderMessage) (hub.ForwardCreateInstanceToLeaderResponse, error) {
	l.reconciler.CreateInstance(ctx, msg.ID)

	return hub.ForwardCreateInstanceToLeaderResponse{}, nil
}

func (l *LeaderServiceImpl) OnForwardModifyInstance(ctx context.Context, msg hub.ForwardModifyInstanceToLeaderMessage) (hub.ForwardModifyInstanceToLeaderResponse, error) {
	l.reconciler.ModifyInstance(ctx, msg.ID)

	return hub.ForwardModifyInstanceToLeaderResponse{}, nil
}

func (l *LeaderServiceImpl) OnForwardReconcilePool(ctx context.Context, msg hub.ForwardReconcilePoolToLeaderMessage) (hub.ForwardReconcilePoolToLeaderResponse, error) {
	l.reconciler.ReconcilePool(ctx, msg.ID)

	return hub.ForwardReconcilePoolToLeaderResponse{}, nil
}

func (l *LeaderServiceImpl) OnForwardReconcileVolume(ctx context.Context, msg hub.ForwardReconcileVolumeToLeaderMessage) (hub.ForwardReconcileVolumeToLeaderResponse, error) {
	l.reconciler.ReconcileVolume(ctx, msg.ID)

	return hub.ForwardReconcileVolumeToLeaderResponse{}, nil
}

func (l *LeaderServiceImpl) OnForwardReconcileNetwork(ctx context.Context, msg hub.ForwardReconcileNetworkToLeaderMessage) (hub.ForwardReconcileNetworkToLeaderResponse, error) {
	l.reconciler.ReconcileNetwork(ctx, msg.ID)

	return hub.ForwardReconcileNetworkToLeaderResponse{}, nil
}
