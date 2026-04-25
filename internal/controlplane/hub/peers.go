package hub

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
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

type ForwardCreateInstanceToLeaderMessage struct {
	Id               uuid.UUID
	StartImmediately bool
}

type ForwardCreateInstanceToLeaderResponse struct{}

func (p *Peer) ForwardCreateInstanceToLeader(ctx context.Context, msg ForwardCreateInstanceToLeaderMessage) (ForwardCreateInstanceToLeaderResponse, error) {
	panic("implement me")
}

type ForwardModifyInstanceToLeaderMessage struct {
	Id uuid.UUID
}

type ForwardModifyInstanceToLeaderResponse struct{}

func (p *Peer) ForwardModifyInstanceToLeader(ctx context.Context, msg ForwardModifyInstanceToLeaderMessage) (ForwardModifyInstanceToLeaderResponse, error) {
	panic("implement me")
}

type LeaderService interface {
	OnForwardCreateInstance(ctx context.Context, msg ForwardCreateInstanceToLeaderMessage) (ForwardCreateInstanceToLeaderResponse, error)
	OnForwardModifyInstance(ctx context.Context, msg ForwardModifyInstanceToLeaderMessage) (ForwardModifyInstanceToLeaderResponse, error)
}
