package terminal

import (
	proto "beanstack/api/agent/terminal"
	"beanstack/internal/agent/services"
	"beanstack/internal/shared/interceptors"
	"context"

	"github.com/The127/ioc"
	"github.com/google/uuid"
)

//goland:noinspection GoNameStartsWithPackageName
type TerminalServiceServer struct {
	proto.UnimplementedTerminalServiceServer
}

func NewTerminalServiceServer() *TerminalServiceServer {
	return &TerminalServiceServer{}
}

func (s *TerminalServiceServer) NotifyTerminalServerStarted(ctx context.Context, req *proto.TerminalServerStartedRequest) (*proto.TerminalServerStartedResponse, error) {
	scope := interceptors.GetScope(ctx)
	terminalService := ioc.GetDependency[services.TerminalService](scope)

	instanceId := uuid.MustParse(req.GetInstanceId())
	terminalService.NotifyTerminalReady(instanceId, int(req.Port))

	return &proto.TerminalServerStartedResponse{}, nil
}
