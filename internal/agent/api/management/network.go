package management

import (
	proto "beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	"beanstack/internal/agent/commands"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/mediatr"
	"github.com/google/uuid"
)

type NetworkServiceServer struct {
	managementconnect.UnimplementedNetworkServiceHandler
	mediator mediatr.Mediator
}

func NewNetworkServiceServer(mediator mediatr.Mediator) *NetworkServiceServer {
	return &NetworkServiceServer{mediator: mediator}
}

func (s *NetworkServiceServer) UpdateAdapter(ctx context.Context, req *connect.Request[proto.UpdateAdapterRequest]) (*connect.Response[proto.UpdateAdapterResponse], error) {
	adapterID, err := uuid.Parse(req.Msg.GetAdapterId())
	if err != nil {
		return nil, fmt.Errorf("parsing adapter id %q: %w", req.Msg.GetAdapterId(), err)
	}

	_, err = mediatr.Send[commands.UpdateAdapterResult](ctx, s.mediator, commands.UpdateAdapterCommand{
		AdapterID:         adapterID,
		FixedAddresses:    req.Msg.GetFixedAddresses(),
		FloatingAddresses: req.Msg.GetFloatingAddresses(),
		ConfigVersion:     req.Msg.GetConfigVersion(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.UpdateAdapterResponse{}), nil
}

func (s *NetworkServiceServer) UpdateNetwork(ctx context.Context, req *connect.Request[proto.UpdateNetworkRequest]) (*connect.Response[proto.UpdateNetworkResponse], error) {
	networkID, err := uuid.Parse(req.Msg.GetNetworkId())
	if err != nil {
		return nil, fmt.Errorf("parsing network id %q: %w", req.Msg.GetNetworkId(), err)
	}

	dnsMode, err := dnsModeFromWire(req.Msg.GetDnsMode())
	if err != nil {
		return nil, err
	}

	_, err = mediatr.Send[commands.UpdateNetworkResult](ctx, s.mediator, commands.UpdateNetworkCommand{
		NetworkID:      networkID,
		DNSMode:        dnsMode,
		DNSNameservers: req.Msg.GetDnsNameservers(),
		ConfigVersion:  req.Msg.GetConfigVersion(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.UpdateNetworkResponse{}), nil
}
