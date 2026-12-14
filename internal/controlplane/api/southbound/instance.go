package southbound

import (
	"beanstack/api/controlplane/southbound/southboundconnect"
)

type InstanceServiceServer struct {
	southboundconnect.UnimplementedInstanceServiceHandler
}

func NewInstanceServiceServer() *InstanceServiceServer {
	return &InstanceServiceServer{}
}
