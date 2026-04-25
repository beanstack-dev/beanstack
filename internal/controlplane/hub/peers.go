package hub

import (
	"context"
	"errors"
	"fmt"

	"github.com/nats-io/nats.go"
)

var ErrNoLeader = errors.New("no leader available")

type Peer struct {
	nc *nats.Conn
}

func NewPeer(ctx context.Context, url string) (*Peer, error) {
	nc, err := nats.Connect(url)
	if err != nil {
		return nil, fmt.Errorf("connecting to nats: %w", err)
	}

	return &Peer{
		nc: nc,
	}, nil
}

func (p *Peer) Close() error {
	panic("implement me")
}

func (p *Peer) ConnectLeader(ctx context.Context, svc LeaderService) error {
	panic("implement me")
}

func (p *Peer) DisconnectLeader(ctx context.Context) error {
	panic("implement me")
}

type ForwardJoinRequestToLeaderMessage struct{}

type ForwardJoinRequestToLeaderResponse struct{}

func (p *Peer) ForwardJoinRequestToLeader(ctx context.Context, msg ForwardJoinRequestToLeaderMessage) (ForwardJoinRequestToLeaderResponse, error) {
	panic("implement me")
}

type NotifyLeaderOfNodeJoinMessage struct{}

func (p *Peer) NotifyLeaderOfNodeJoin(ctx context.Context, msg NotifyLeaderOfNodeJoinMessage) error {
	panic("implement me")
}

type LeaderService interface {
	OnForwardJoinRequest(ctx context.Context, msg ForwardJoinRequestToLeaderMessage) (ForwardJoinRequestToLeaderResponse, error)
	OnNotifyLeaderOfNodeJoin(ctx context.Context, msg NotifyLeaderOfNodeJoinMessage) error
}
