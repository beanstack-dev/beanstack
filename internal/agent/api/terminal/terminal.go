package terminal

import (
	proto "beanstack/api/agent/terminal"
	"beanstack/internal/agent/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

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

	instanceId, err := uuid.Parse(req.GetInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.GetInstanceId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceId))

	terminalService.NotifyTerminalReady(instanceId, int(req.Port))

	return &proto.TerminalServerStartedResponse{}, nil
}
