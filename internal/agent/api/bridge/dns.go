package bridge

import proto "beanstack/api/agent/bridge"

type DnsServiceServer struct {
	proto.UnimplementedDnsServiceServer
}

func NewQemuServiceServer() *DnsServiceServer {
	return &DnsServiceServer{}
}
