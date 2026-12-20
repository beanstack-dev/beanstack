package terminal

import (
	proto "beanstack/api/agent/terminal"
	"beanstack/api/agent/terminal/terminalconnect"
	"beanstack/internal/agent/services"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/google/uuid"
)

//goland:noinspection GoNameStartsWithPackageName
type TerminalServiceServer struct {
	terminalconnect.UnimplementedTerminalServiceHandler

	terminalService services.TerminalService
}

func NewTerminalServiceServer(terminalService services.TerminalService) *TerminalServiceServer {
	return &TerminalServiceServer{
		terminalService: terminalService,
	}
}

func (s *TerminalServiceServer) NotifyTerminalServerStarted(_ context.Context, req *connect.Request[proto.TerminalServerStartedRequest]) (*connect.Response[proto.TerminalServerStartedResponse], error) {
	instanceID, err := uuid.Parse(req.Msg.GetInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetInstanceId(), err)
	}

	s.terminalService.NotifyTerminalReady(instanceID, int(req.Msg.Port))

	return connect.NewResponse(&proto.TerminalServerStartedResponse{}), nil
}
