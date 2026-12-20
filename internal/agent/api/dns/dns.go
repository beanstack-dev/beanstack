package dns

import (
	proto "beanstack/api/agent/dns"
	"beanstack/api/agent/dns/dnsconnect"
	"beanstack/api/controlplane/southbound"
	"beanstack/api/controlplane/southbound/southboundconnect"
	"beanstack/internal/agent/db"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/node"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"context"
	"fmt"

	"connectrpc.com/connect"
)

//goland:noinspection GoNameStartsWithPackageName
type DNSServiceServer struct {
	dnsconnect.UnimplementedDnsServiceHandler

	dbFactory         db.Factory
	nodeConfig        node.Config
	tlsConfigProvider tlsConfig.Provider
}

func NewDNSServiceServer(dbFactory db.Factory, nodeConfig node.Config, tlsConfigProvider tlsConfig.Provider) *DNSServiceServer {
	return &DNSServiceServer{
		dbFactory:         dbFactory,
		nodeConfig:        nodeConfig,
		tlsConfigProvider: tlsConfigProvider,
	}
}

func (s *DNSServiceServer) ResolveName(ctx context.Context, req *connect.Request[proto.ResolveNameRequest]) (*connect.Response[proto.ResolveNameResponse], error) {
	dbContext, err := s.dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	instanceID, err := resolveRequestingInstance(ctx, dbContext, req.Msg.GetInterfaceIndex())
	if err != nil {
		return nil, err
	}

	conn, err := network.NewConnectConn(s.nodeConfig.ControlPlaneAddress, s.tlsConfigProvider.ClientConfig(""))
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
