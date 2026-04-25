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

func (l *LeaderServiceImpl) OnForwardJoinRequest(ctx context.Context, msg hub.ForwardJoinRequestToLeaderMessage) (hub.ForwardJoinRequestToLeaderResponse, error) {
	panic("implement me")
}

func (l *LeaderServiceImpl) OnNotifyLeaderOfNodeJoin(ctx context.Context, msg hub.NotifyLeaderOfNodeJoinMessage) error {
	panic("implement me")
}
