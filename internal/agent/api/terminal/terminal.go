package terminal

import (
	proto "beanstack/api/agent/terminal"
	"beanstack/api/agent/terminal/terminalconnect"
	"beanstack/internal/agent/commands"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/mediatr"
	"github.com/google/uuid"
)

//goland:noinspection GoNameStartsWithPackageName
type TerminalServiceServer struct {
	terminalconnect.UnimplementedTerminalServiceHandler
	mediator mediatr.Mediator
}

func NewTerminalServiceServer(mediator mediatr.Mediator) *TerminalServiceServer {
	return &TerminalServiceServer{mediator: mediator}
}

func (s *TerminalServiceServer) NotifyTerminalServerStarted(ctx context.Context, req *connect.Request[proto.TerminalServerStartedRequest]) (*connect.Response[proto.TerminalServerStartedResponse], error) {
	instanceID, err := uuid.Parse(req.Msg.GetInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetInstanceId(), err)
	}

	_, err = mediatr.Send[commands.NotifyTerminalServerStartedResult](ctx, s.mediator, commands.NotifyTerminalServerStartedCommand{
		InstanceID: instanceID,
		Port:       int(req.Msg.GetPort()),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.TerminalServerStartedResponse{}), nil
}
