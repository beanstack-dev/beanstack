package southbound

import (
	"beanstack/api/controlplane/southbound/southboundconnect"
	"beanstack/internal/shared/interceptors"
	"context"

	"github.com/The127/ioc"
	"github.com/The127/mediatr"
)

type InstanceServiceServer struct {
	southboundconnect.UnimplementedInstanceServiceHandler
}

func NewInstanceServiceServer() *InstanceServiceServer {
	return &InstanceServiceServer{}
}

func (s *InstanceServiceServer) mediator(ctx context.Context) mediatr.Mediator {
	return ioc.GetDependency[mediatr.Mediator](interceptors.GetScope(ctx))
}
