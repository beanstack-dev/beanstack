package dhcp

import (
	proto "beanstack/api/agent/dhcp"
	"beanstack/api/agent/dhcp/dhcpconnect"
	"beanstack/internal/agent/queries"
	"context"
	"errors"

	"connectrpc.com/connect"
	"github.com/The127/mediatr"
)

const leaseSeconds = 3600

//goland:noinspection GoNameStartsWithPackageName
type DhcpServiceServer struct {
	dhcpconnect.UnimplementedDhcpServiceHandler
	mediator mediatr.Mediator
}

func NewDhcpServiceServer(mediator mediatr.Mediator) *DhcpServiceServer {
	return &DhcpServiceServer{mediator: mediator}
}

func (s *DhcpServiceServer) ResolveLease(ctx context.Context, req *connect.Request[proto.ResolveLeaseRequest]) (*connect.Response[proto.ResolveLeaseResponse], error) {
	result, err := mediatr.Send[queries.ResolveLeaseResult](ctx, s.mediator, queries.ResolveLeaseQuery{
		InterfaceIndex: req.Msg.GetInterfaceIndex(),
		MACAddress:     req.Msg.GetMacAddress(),
	})
	if err != nil {
		return nil, err
	}

	if result.Lease == nil {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("no lease for this adapter"))
	}

	return connect.NewResponse(&proto.ResolveLeaseResponse{
		Address:        result.Lease.Address,
		PrefixLength:   result.Lease.PrefixLength,
		Router:         result.Lease.Router,
		ServerAddress:  result.Lease.ServerAddress,
		LeaseSeconds:   leaseSeconds,
		DnsNameservers: result.Lease.Nameservers,
	}), nil
}

func (s *DhcpServiceServer) ResolveLease6(ctx context.Context, req *connect.Request[proto.ResolveLease6Request]) (*connect.Response[proto.ResolveLease6Response], error) {
	result, err := mediatr.Send[queries.ResolveLease6Result](ctx, s.mediator, queries.ResolveLease6Query{
		InterfaceIndex: req.Msg.GetInterfaceIndex(),
		MACAddress:     req.Msg.GetMacAddress(),
	})
	if err != nil {
		return nil, err
	}

	if result.Lease == nil {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("no lease for this adapter"))
	}

	return connect.NewResponse(&proto.ResolveLease6Response{
		Address:      result.Lease.Address,
		PrefixLength: result.Lease.PrefixLength,
		LeaseSeconds: leaseSeconds,
	}), nil
}

func routerToWire(router *queries.Router6) *proto.Router6 {
	return &proto.Router6{
		InterfaceIndex:   router.InterfaceIndex,
		MacAddress:       router.MACAddress,
		Prefix:           router.Prefix,
		NatEnabled:       router.NATEnabled,
		RouterMacAddress: router.RouterMACAddress,
	}
}

func (s *DhcpServiceServer) ResolveRouter6(ctx context.Context, req *connect.Request[proto.ResolveRouter6Request]) (*connect.Response[proto.ResolveRouter6Response], error) {
	result, err := mediatr.Send[queries.ResolveRouter6Result](ctx, s.mediator, queries.ResolveRouter6Query{
		InterfaceIndex: req.Msg.GetInterfaceIndex(),
		MACAddress:     req.Msg.GetMacAddress(),
	})
	if err != nil {
		return nil, err
	}

	if result.Router == nil {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("no router for this adapter"))
	}

	return connect.NewResponse(&proto.ResolveRouter6Response{Router: routerToWire(result.Router)}), nil
}

func (s *DhcpServiceServer) ListRouters6(ctx context.Context, _ *connect.Request[proto.ListRouters6Request]) (*connect.Response[proto.ListRouters6Response], error) {
	result, err := mediatr.Send[queries.ListRouters6Result](ctx, s.mediator, queries.ListRouters6Query{})
	if err != nil {
		return nil, err
	}

	response := &proto.ListRouters6Response{}
	for _, router := range result.Routers {
		response.Routers = append(response.Routers, routerToWire(router))
	}

	return connect.NewResponse(response), nil
}
