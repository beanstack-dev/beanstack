package terminal

import (
	proto "beanstack/api/agent/terminal"
	"beanstack/api/agent/terminal/terminalconnect"
	"beanstack/internal/agent/services"
	"beanstack/internal/shared/interceptors"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/google/uuid"
)

//goland:noinspection GoNameStartsWithPackageName
type TerminalServiceServer struct {
	terminalconnect.UnimplementedTerminalServiceHandler
}

func NewTerminalServiceServer() *TerminalServiceServer {
	return &TerminalServiceServer{}
}

func (s *TerminalServiceServer) NotifyTerminalServerStarted(ctx context.Context, req *connect.Request[proto.TerminalServerStartedRequest]) (*connect.Response[proto.TerminalServerStartedResponse], error) {
	scope := interceptors.GetScope(ctx)
	terminalService := ioc.GetDependency[services.TerminalService](scope)

	instanceID, err := uuid.Parse(req.Msg.GetInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetInstanceId(), err)
	}

	terminalService.NotifyTerminalReady(instanceID, int(req.Msg.Port))

	return connect.NewResponse(&proto.TerminalServerStartedResponse{}), nil
}
