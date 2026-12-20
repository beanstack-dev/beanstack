package dns

import (
	proto "beanstack/api/agent/dns"
	"beanstack/api/agent/dns/dnsconnect"
	"beanstack/internal/agent/queries"
	"context"

	"connectrpc.com/connect"
	"github.com/The127/mediatr"
)

//goland:noinspection GoNameStartsWithPackageName
type DNSServiceServer struct {
	dnsconnect.UnimplementedDnsServiceHandler
	mediator mediatr.Mediator
}

func NewDNSServiceServer(mediator mediatr.Mediator) *DNSServiceServer {
	return &DNSServiceServer{mediator: mediator}
}

func (s *DNSServiceServer) ResolveName(ctx context.Context, req *connect.Request[proto.ResolveNameRequest]) (*connect.Response[proto.ResolveNameResponse], error) {
	result, err := mediatr.Send[queries.ResolveInstanceNameResult](ctx, s.mediator, queries.ResolveInstanceNameQuery{
		InterfaceIndex: req.Msg.GetInterfaceIndex(),
		InstanceName:   req.Msg.GetInstanceName(),
		NetworkName:    req.Msg.GetNetworkName(),
	})
	if err != nil {
		return nil, err
	}

	response := &proto.ResolveNameResponse{}
	for _, name := range result.Names {
		response.Addresses = append(response.Addresses, &proto.ResolvedName{
			Address:     name.Address,
			NetworkName: name.NetworkName,
		})
	}

	return connect.NewResponse(response), nil
}
