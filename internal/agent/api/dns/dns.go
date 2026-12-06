package dns

import (
	proto "beanstack/api/agent/dns"
	"beanstack/api/agent/dns/dnsconnect"
	"beanstack/api/controlplane/southbound"
	"beanstack/internal/agent/db"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/node"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

//goland:noinspection GoNameStartsWithPackageName
type DNSServiceServer struct {
	dnsconnect.UnimplementedDnsServiceHandler
}

func NewDNSServiceServer() *DNSServiceServer {
	return &DNSServiceServer{}
}

func (s *DNSServiceServer) ResolveName(ctx context.Context, req *connect.Request[proto.ResolveNameRequest]) (*connect.Response[proto.ResolveNameResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	instanceID, err := resolveRequestingInstance(ctx, dbContext, req.Msg.GetInterfaceIndex())
	if err != nil {
		return nil, err
	}

	nodeConfig := ioc.GetDependency[node.Config](scope)
	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](scope)

	target, err := network.DialTargetForURL(nodeConfig.ControlPlaneAddress)
	if err != nil {
		return nil, fmt.Errorf("parsing control plane address: %w", err)
	}

	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(credentials.NewTLS(tlsConfigProvider.ClientConfig(""))), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, fmt.Errorf("creating control plane grpc client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := southbound.NewInstanceServiceClient(conn)

	resolved, err := client.ResolveInstanceName(ctx, &southbound.ResolveInstanceNameRequest{
		RequestingInstanceId: instanceID.String(),
		InstanceName:         req.Msg.GetInstanceName(),
		NetworkName:          req.Msg.GetNetworkName(),
	})
	if err != nil {
		return nil, fmt.Errorf("resolving name via control plane: %w", err)
	}

	response := &proto.ResolveNameResponse{}
	for _, address := range resolved.GetAddresses() {
		response.Addresses = append(response.Addresses, &proto.ResolvedName{
			Address:     address.GetAddress(),
			NetworkName: address.GetNetworkName(),
		})
	}

	return connect.NewResponse(response), nil
}
