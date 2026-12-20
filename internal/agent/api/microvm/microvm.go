package microvm

import (
	proto "beanstack/api/agent/microvm"
	"beanstack/api/agent/microvm/microvmconnect"
	"beanstack/internal/agent/commands"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/mediatr"
	"github.com/google/uuid"
)

//goland:noinspection GoNameStartsWithPackageName
type MicroVMServiceServer struct {
	microvmconnect.UnimplementedMicroVmServiceHandler
	mediator mediatr.Mediator
}

func NewMicroVMServiceServer(mediator mediatr.Mediator) *MicroVMServiceServer {
	return &MicroVMServiceServer{mediator: mediator}
}

func (s *MicroVMServiceServer) NotifyAboutMicroVMManagerRestart(ctx context.Context, _ *connect.Request[proto.NotifyAboutMicroVMManagerRestartRequest]) (*connect.Response[proto.NotifyAboutMicroVMManagerRestartResponse], error) {
	_, err := mediatr.Send[commands.NotifyAboutMicroVMManagerRestartResult](ctx, s.mediator, commands.NotifyAboutMicroVMManagerRestartCommand{})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.NotifyAboutMicroVMManagerRestartResponse{}), nil
}

func (s *MicroVMServiceServer) NotifyMicroVMStarted(ctx context.Context, req *connect.Request[proto.NotifyMicroVMStartedRequest]) (*connect.Response[proto.NotifyMicroVMStartedResponse], error) {
	id, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetId(), err)
	}

	_, err = mediatr.Send[commands.NotifyMicroVMStartedResult](ctx, s.mediator, commands.NotifyMicroVMStartedCommand{
		ID:              id,
		UnixTimestampMs: req.Msg.GetUnixTimestampMs(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.NotifyMicroVMStartedResponse{}), nil
}

func (s *MicroVMServiceServer) NotifyMicroVMStopped(ctx context.Context, req *connect.Request[proto.NotifyMicroVMStoppedRequest]) (*connect.Response[proto.NotifyMicroVMStoppedResponse], error) {
	id, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetId(), err)
	}

	_, err = mediatr.Send[commands.NotifyMicroVMStoppedResult](ctx, s.mediator, commands.NotifyMicroVMStoppedCommand{
		ID:              id,
		UnixTimestampMs: req.Msg.GetUnixTimestampMs(),
		GuestInitiated:  req.Msg.GetGuest(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.NotifyMicroVMStoppedResponse{}), nil
}

func (s *MicroVMServiceServer) NotifyMicroVMRestarted(ctx context.Context, req *connect.Request[proto.NotifyMicroVMRestartedRequest]) (*connect.Response[proto.NotifyMicroVMRestartedResponse], error) {
	id, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetId(), err)
	}

	_, err = mediatr.Send[commands.NotifyMicroVMRestartedResult](ctx, s.mediator, commands.NotifyMicroVMRestartedCommand{
		ID:              id,
		UnixTimestampMs: req.Msg.GetUnixTimestampMs(),
		GuestInitiated:  req.Msg.GetGuest(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.NotifyMicroVMRestartedResponse{}), nil
}
