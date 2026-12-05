package hub

import (
	"beanstack/internal/shared/logging"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
)

var ErrNoLeader = errors.New("no leader available")

const (
	subjectForwardCreateInstance   = "controlplane.leader.create_instance"
	subjectForwardModifyInstance   = "controlplane.leader.modify_instance"
	subjectForwardReconcilePool    = "controlplane.leader.reconcile_pool"
	subjectForwardReconcileVolume  = "controlplane.leader.reconcile_volume"
	subjectForwardReconcileNetwork = "controlplane.leader.reconcile_network"

	defaultRequestTimeout = 2 * time.Minute
)

type Peer struct {
	nc *nats.Conn

	mu   sync.Mutex
	subs []*nats.Subscription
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
	p.nc.Close()
	return nil
}

func (p *Peer) ConnectLeader(ctx context.Context, svc LeaderService) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.subs) > 0 {
		return errors.New("already connected as leader")
	}

	createSub, err := natsSubscribe(p.nc, subjectForwardCreateInstance, svc.OnForwardCreateInstance)
	if err != nil {
		return fmt.Errorf("subscribing to %s: %w", subjectForwardCreateInstance, err)
	}

	modifySub, err := natsSubscribe(p.nc, subjectForwardModifyInstance, svc.OnForwardModifyInstance)
	if err != nil {
		_ = createSub.Unsubscribe()
		return fmt.Errorf("subscribing to %s: %w", subjectForwardModifyInstance, err)
	}

	reconcilePoolSub, err := natsSubscribe(p.nc, subjectForwardReconcilePool, svc.OnForwardReconcilePool)
	if err != nil {
		_ = createSub.Unsubscribe()
		_ = modifySub.Unsubscribe()

		return fmt.Errorf("subscribing to %s: %w", subjectForwardReconcilePool, err)
	}

	reconcileVolumeSub, err := natsSubscribe(p.nc, subjectForwardReconcileVolume, svc.OnForwardReconcileVolume)
	if err != nil {
		_ = createSub.Unsubscribe()
		_ = modifySub.Unsubscribe()
		_ = reconcilePoolSub.Unsubscribe()

		return fmt.Errorf("subscribing to %s: %w", subjectForwardReconcileVolume, err)
	}

	reconcileNetworkSub, err := natsSubscribe(p.nc, subjectForwardReconcileNetwork, svc.OnForwardReconcileNetwork)
	if err != nil {
		_ = createSub.Unsubscribe()
		_ = modifySub.Unsubscribe()
		_ = reconcilePoolSub.Unsubscribe()
		_ = reconcileVolumeSub.Unsubscribe()

		return fmt.Errorf("subscribing to %s: %w", subjectForwardReconcileNetwork, err)
	}

	p.subs = []*nats.Subscription{createSub, modifySub, reconcilePoolSub, reconcileVolumeSub, reconcileNetworkSub}

	return nil
}

func (p *Peer) DisconnectLeader(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	var firstErr error

	for _, sub := range p.subs {
		err := sub.Unsubscribe()
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}

	p.subs = nil

	if firstErr != nil {
		return fmt.Errorf("unsubscribing: %w", firstErr)
	}

	return nil
}

type ForwardCreateInstanceToLeaderMessage struct {
	Id uuid.UUID
}

type ForwardCreateInstanceToLeaderResponse struct{}

func (p *Peer) ForwardCreateInstanceToLeader(ctx context.Context, msg ForwardCreateInstanceToLeaderMessage) (ForwardCreateInstanceToLeaderResponse, error) {
	return natsRequest[ForwardCreateInstanceToLeaderMessage, ForwardCreateInstanceToLeaderResponse](ctx, p.nc, subjectForwardCreateInstance, msg)
}

type ForwardModifyInstanceToLeaderMessage struct {
	Id uuid.UUID
}

type ForwardModifyInstanceToLeaderResponse struct{}

func (p *Peer) ForwardModifyInstanceToLeader(ctx context.Context, msg ForwardModifyInstanceToLeaderMessage) (ForwardModifyInstanceToLeaderResponse, error) {
	return natsRequest[ForwardModifyInstanceToLeaderMessage, ForwardModifyInstanceToLeaderResponse](ctx, p.nc, subjectForwardModifyInstance, msg)
}

type ForwardReconcilePoolToLeaderMessage struct {
	Id uuid.UUID
}

type ForwardReconcilePoolToLeaderResponse struct{}

func (p *Peer) ForwardReconcilePoolToLeader(ctx context.Context, msg ForwardReconcilePoolToLeaderMessage) (ForwardReconcilePoolToLeaderResponse, error) {
	return natsRequest[ForwardReconcilePoolToLeaderMessage, ForwardReconcilePoolToLeaderResponse](ctx, p.nc, subjectForwardReconcilePool, msg)
}

type ForwardReconcileVolumeToLeaderMessage struct {
	Id uuid.UUID
}

type ForwardReconcileVolumeToLeaderResponse struct{}

func (p *Peer) ForwardReconcileVolumeToLeader(ctx context.Context, msg ForwardReconcileVolumeToLeaderMessage) (ForwardReconcileVolumeToLeaderResponse, error) {
	return natsRequest[ForwardReconcileVolumeToLeaderMessage, ForwardReconcileVolumeToLeaderResponse](ctx, p.nc, subjectForwardReconcileVolume, msg)
}

type ForwardReconcileNetworkToLeaderMessage struct {
	Id uuid.UUID
}

type ForwardReconcileNetworkToLeaderResponse struct{}

func (p *Peer) ForwardReconcileNetworkToLeader(ctx context.Context, msg ForwardReconcileNetworkToLeaderMessage) (ForwardReconcileNetworkToLeaderResponse, error) {
	return natsRequest[ForwardReconcileNetworkToLeaderMessage, ForwardReconcileNetworkToLeaderResponse](ctx, p.nc, subjectForwardReconcileNetwork, msg)
}

type LeaderService interface {
	OnForwardCreateInstance(ctx context.Context, msg ForwardCreateInstanceToLeaderMessage) (ForwardCreateInstanceToLeaderResponse, error)
	OnForwardModifyInstance(ctx context.Context, msg ForwardModifyInstanceToLeaderMessage) (ForwardModifyInstanceToLeaderResponse, error)
	OnForwardReconcilePool(ctx context.Context, msg ForwardReconcilePoolToLeaderMessage) (ForwardReconcilePoolToLeaderResponse, error)
	OnForwardReconcileVolume(ctx context.Context, msg ForwardReconcileVolumeToLeaderMessage) (ForwardReconcileVolumeToLeaderResponse, error)
	OnForwardReconcileNetwork(ctx context.Context, msg ForwardReconcileNetworkToLeaderMessage) (ForwardReconcileNetworkToLeaderResponse, error)
}

func natsRequest[Req, Resp any](ctx context.Context, nc *nats.Conn, subject string, req Req) (Resp, error) {
	var zero Resp

	data, err := json.Marshal(req)
	if err != nil {
		return zero, fmt.Errorf("marshalling request: %w", err)
	}

	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc

		ctx, cancel = context.WithTimeout(ctx, defaultRequestTimeout)
		defer cancel()
	}

	natsMsg := nats.NewMsg(subject)
	natsMsg.Data = data

	reply, err := nc.RequestMsgWithContext(ctx, natsMsg)
	if err != nil {
		if errors.Is(err, nats.ErrNoResponders) {
			return zero, ErrNoLeader
		}

		return zero, fmt.Errorf("nats request to %s: %w", subject, err)
	}

	if errStr := reply.Header.Get("error"); errStr != "" {
		return zero, errors.New(errStr)
	}

	var resp Resp

	err = json.Unmarshal(reply.Data, &resp)
	if err != nil {
		return zero, fmt.Errorf("unmarshalling response: %w", err)
	}

	return resp, nil
}

func natsSubscribe[Req, Resp any](nc *nats.Conn, subject string, handler func(context.Context, Req) (Resp, error)) (*nats.Subscription, error) {
	return nc.Subscribe(subject, func(msg *nats.Msg) {
		respondError := func(err error) {
			reply := &nats.Msg{Header: nats.Header{"error": []string{err.Error()}}}

			respErr := msg.RespondMsg(reply)
			if respErr != nil {
				logging.Logger.Errorf("responding error on %s: %s", subject, respErr)
			}
		}

		var req Req

		err := json.Unmarshal(msg.Data, &req)
		if err != nil {
			respondError(fmt.Errorf("unmarshalling request: %w", err))
			return
		}

		resp, err := handler(context.Background(), req)
		if err != nil {
			respondError(err)
			return
		}

		data, err := json.Marshal(resp)
		if err != nil {
			respondError(fmt.Errorf("marshalling response: %w", err))
			return
		}

		err = msg.Respond(data)
		if err != nil {
			logging.Logger.Errorf("responding on %s: %s", subject, err)
		}
	})
}
