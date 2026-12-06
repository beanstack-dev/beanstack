package dns

import (
	proto "beanstack/api/agent/dns"
	"beanstack/api/agent/dns/dnsconnect"
	"beanstack/api/controlplane/southbound"
	"beanstack/api/controlplane/southbound/southboundconnect"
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

	conn, err := network.NewConnectConn(nodeConfig.ControlPlaneAddress, tlsConfigProvider.ClientConfig(""))
	if err != nil {
		return nil, fmt.Errorf("creating control plane client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := southboundconnect.NewInstanceServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	resolved, err := client.ResolveInstanceName(ctx, connect.NewRequest(&southbound.ResolveInstanceNameRequest{
		RequestingInstanceId: instanceID.String(),
		InstanceName:         req.Msg.GetInstanceName(),
		NetworkName:          req.Msg.GetNetworkName(),
	}))
	if err != nil {
		return nil, fmt.Errorf("resolving name via control plane: %w", err)
	}

	response := &proto.ResolveNameResponse{}
	for _, address := range resolved.Msg.GetAddresses() {
		response.Addresses = append(response.Addresses, &proto.ResolvedName{
			Address:     address.GetAddress(),
			NetworkName: address.GetNetworkName(),
		})
	}

	return connect.NewResponse(response), nil
}
