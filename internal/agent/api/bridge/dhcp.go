package bridge

import proto "beanstack/api/agent/bridge"

type DhcpServiceServer struct {
	proto.UnimplementedDhcpServiceServer
}

func NewDhcpServiceServer() *DhcpServiceServer {
	return &DhcpServiceServer{}
}
