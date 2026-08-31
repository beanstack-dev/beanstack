package dhcp

import (
	proto "beanstack/api/agent/dhcp"
	"beanstack/internal/agent/db"
	"beanstack/internal/shared/interceptors"
	"context"
	"fmt"

	"github.com/The127/ioc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const leaseSeconds = 3600

//goland:noinspection GoNameStartsWithPackageName
type DhcpServiceServer struct {
	proto.UnimplementedDhcpServiceServer
}

func NewDhcpServiceServer() *DhcpServiceServer {
	return &DhcpServiceServer{}
}

func (s *DhcpServiceServer) ResolveLease(ctx context.Context, req *proto.ResolveLeaseRequest) (*proto.ResolveLeaseResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	lease, err := resolveLease(ctx, dbContext, req.GetInterfaceIndex(), req.GetMacAddress())
	if err != nil {
		return nil, err
	}

	if lease == nil {
		return nil, status.Error(codes.NotFound, "no lease for this adapter")
	}

	return &proto.ResolveLeaseResponse{
		Address:        lease.address,
		PrefixLength:   lease.prefixLength,
		Router:         lease.router,
		ServerAddress:  lease.serverAddress,
		LeaseSeconds:   leaseSeconds,
		DnsNameservers: lease.nameservers,
	}, nil
}

func (s *DhcpServiceServer) ResolveLease6(ctx context.Context, req *proto.ResolveLease6Request) (*proto.ResolveLease6Response, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	lease, err := resolveLease6(ctx, dbContext, req.GetInterfaceIndex(), req.GetMacAddress())
	if err != nil {
		return nil, err
	}

	if lease == nil {
		return nil, status.Error(codes.NotFound, "no lease for this adapter")
	}

	return &proto.ResolveLease6Response{
		Address:      lease.address,
		PrefixLength: lease.prefixLength,
		LeaseSeconds: leaseSeconds,
	}, nil
}
