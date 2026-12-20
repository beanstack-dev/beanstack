package qemu

import (
	proto "beanstack/api/agent/qemu"
	"beanstack/api/agent/qemu/qemuconnect"
	"beanstack/internal/agent/commands"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/mediatr"
	"github.com/google/uuid"
)

//goland:noinspection GoNameStartsWithPackageName
type QemuServiceServer struct {
	qemuconnect.UnimplementedQemuServiceHandler
	mediator mediatr.Mediator
}

func NewQemuServiceServer(mediator mediatr.Mediator) *QemuServiceServer {
	return &QemuServiceServer{mediator: mediator}
}

func (s *QemuServiceServer) NotifyAboutQemuManagerRestart(ctx context.Context, req *connect.Request[proto.QemuManagerRestartedRequest]) (*connect.Response[proto.QemuManagerRestartedResponse], error) {
	knownVMIDs := make([]uuid.UUID, 0, len(req.Msg.GetKnownVmIds()))

	for _, raw := range req.Msg.GetKnownVmIds() {
		id, err := uuid.Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid known vm id %q: %w", raw, err)
		}

		knownVMIDs = append(knownVMIDs, id)
	}

	_, err := mediatr.Send[commands.NotifyAboutQemuManagerRestartResult](ctx, s.mediator, commands.NotifyAboutQemuManagerRestartCommand{KnownVMIDs: knownVMIDs})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.QemuManagerRestartedResponse{}), nil
}

func (s *QemuServiceServer) NotifyVMStarted(ctx context.Context, req *connect.Request[proto.NotifyVMStartedRequest]) (*connect.Response[proto.NotifyVMStartedResponse], error) {
	id, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetId(), err)
	}

	_, err = mediatr.Send[commands.NotifyVMStartedResult](ctx, s.mediator, commands.NotifyVMStartedCommand{
		ID:              id,
		UnixTimestampMs: req.Msg.GetUnixTimestampMs(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.NotifyVMStartedResponse{}), nil
}

func (s *QemuServiceServer) NotifyVMStopped(ctx context.Context, req *connect.Request[proto.NotifyVMStoppedRequest]) (*connect.Response[proto.NotifyVMStoppedResponse], error) {
	id, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetId(), err)
	}

	_, err = mediatr.Send[commands.NotifyVMStoppedResult](ctx, s.mediator, commands.NotifyVMStoppedCommand{
		ID:              id,
		UnixTimestampMs: req.Msg.GetUnixTimestampMs(),
		GuestInitiated:  req.Msg.GetGuest(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.NotifyVMStoppedResponse{}), nil
}

func (s *QemuServiceServer) NotifyVMRestarted(ctx context.Context, req *connect.Request[proto.NotifyVMRestartedRequest]) (*connect.Response[proto.NotifyVMRestartedResponse], error) {
	id, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetId(), err)
	}

	_, err = mediatr.Send[commands.NotifyVMRestartedResult](ctx, s.mediator, commands.NotifyVMRestartedCommand{
		ID:              id,
		UnixTimestampMs: req.Msg.GetUnixTimestampMs(),
		GuestInitiated:  req.Msg.GetGuest(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.NotifyVMRestartedResponse{}), nil
}
