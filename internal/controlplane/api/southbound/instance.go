package southbound

import (
	"beanstack/api/controlplane/southbound/southboundconnect"

	"github.com/The127/mediatr"
)

type InstanceServiceServer struct {
	southboundconnect.UnimplementedInstanceServiceHandler
	mediator mediatr.Mediator
}

func NewInstanceServiceServer(mediator mediatr.Mediator) *InstanceServiceServer {
	return &InstanceServiceServer{mediator: mediator}
}
