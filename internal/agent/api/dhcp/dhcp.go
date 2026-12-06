package dhcp

import (
	proto "beanstack/api/agent/dhcp"
	"beanstack/api/agent/dhcp/dhcpconnect"
	"beanstack/internal/agent/db"
	"beanstack/internal/shared/interceptors"
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
)

const leaseSeconds = 3600

//goland:noinspection GoNameStartsWithPackageName
type DhcpServiceServer struct {
	dhcpconnect.UnimplementedDhcpServiceHandler
}

func NewDhcpServiceServer() *DhcpServiceServer {
	return &DhcpServiceServer{}
}

func (s *DhcpServiceServer) ResolveLease(ctx context.Context, req *connect.Request[proto.ResolveLeaseRequest]) (*connect.Response[proto.ResolveLeaseResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	lease, err := resolveLease(ctx, dbContext, req.Msg.GetInterfaceIndex(), req.Msg.GetMacAddress())
	if err != nil {
		return nil, err
	}

	if lease == nil {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("no lease for this adapter"))
	}

	return connect.NewResponse(&proto.ResolveLeaseResponse{
		Address:        lease.address,
		PrefixLength:   lease.prefixLength,
		Router:         lease.router,
		ServerAddress:  lease.serverAddress,
		LeaseSeconds:   leaseSeconds,
		DnsNameservers: lease.nameservers,
	}), nil
}

func (s *DhcpServiceServer) ResolveLease6(ctx context.Context, req *connect.Request[proto.ResolveLease6Request]) (*connect.Response[proto.ResolveLease6Response], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	lease, err := resolveLease6(ctx, dbContext, req.Msg.GetInterfaceIndex(), req.Msg.GetMacAddress())
	if err != nil {
		return nil, err
	}

	if lease == nil {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("no lease for this adapter"))
	}

	return connect.NewResponse(&proto.ResolveLease6Response{
		Address:      lease.address,
		PrefixLength: lease.prefixLength,
		LeaseSeconds: leaseSeconds,
	}), nil
}

func routerToWire(router *router6) *proto.Router6 {
	return &proto.Router6{
		InterfaceIndex:   router.interfaceIndex,
		MacAddress:       router.macAddress,
		Prefix:           router.prefix,
		NatEnabled:       router.natEnabled,
		RouterMacAddress: router.routerMacAddress,
	}
}

func (s *DhcpServiceServer) ResolveRouter6(ctx context.Context, req *connect.Request[proto.ResolveRouter6Request]) (*connect.Response[proto.ResolveRouter6Response], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	router, err := resolveRouter6(ctx, dbContext, req.Msg.GetInterfaceIndex(), req.Msg.GetMacAddress())
	if err != nil {
		return nil, err
	}

	if router == nil {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("no router for this adapter"))
	}

	return connect.NewResponse(&proto.ResolveRouter6Response{Router: routerToWire(router)}), nil
}

func (s *DhcpServiceServer) ListRouters6(ctx context.Context, _ *connect.Request[proto.ListRouters6Request]) (*connect.Response[proto.ListRouters6Response], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	routers, err := listRouters6(ctx, dbContext)
	if err != nil {
		return nil, err
	}

	response := &proto.ListRouters6Response{}
	for _, router := range routers {
		response.Routers = append(response.Routers, routerToWire(router))
	}

	return connect.NewResponse(response), nil
}
