package services

import (
	"beanstack/internal/controlplane/hub"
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
	panic("implement me")
}

func (l *LeaderServiceImpl) OnForwardModifyInstance(ctx context.Context, msg hub.ForwardModifyInstanceToLeaderMessage) (hub.ForwardModifyInstanceToLeaderResponse, error) {
	panic("implement me")
}
