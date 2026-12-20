package container

import (
	proto "beanstack/api/agent/container"
	"beanstack/api/agent/container/containerconnect"
	"beanstack/internal/agent/commands"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/mediatr"
	"github.com/google/uuid"
)

//goland:noinspection GoNameStartsWithPackageName
type ContainerServiceServer struct {
	containerconnect.UnimplementedContainerServiceHandler
	mediator mediatr.Mediator
}

func NewContainerServiceServer(mediator mediatr.Mediator) *ContainerServiceServer {
	return &ContainerServiceServer{mediator: mediator}
}

func (s *ContainerServiceServer) NotifyAboutContainerManagerRestart(ctx context.Context, _ *connect.Request[proto.ContainerManagerRestartedRequest]) (*connect.Response[proto.ContainerManagerRestartedResponse], error) {
	_, err := mediatr.Send[commands.NotifyAboutContainerManagerRestartResult](ctx, s.mediator, commands.NotifyAboutContainerManagerRestartCommand{})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.ContainerManagerRestartedResponse{}), nil
}

func (s *ContainerServiceServer) NotifyContainerStarted(ctx context.Context, req *connect.Request[proto.NotifyContainerStartedRequest]) (*connect.Response[proto.NotifyContainerStartedResponse], error) {
	id, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetId(), err)
	}

	_, err = mediatr.Send[commands.NotifyContainerStartedResult](ctx, s.mediator, commands.NotifyContainerStartedCommand{
		ID:              id,
		UnixTimestampMs: req.Msg.GetUnixTimestampMs(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.NotifyContainerStartedResponse{}), nil
}

func (s *ContainerServiceServer) NotifyContainerStopped(ctx context.Context, req *connect.Request[proto.NotifyContainerStoppedRequest]) (*connect.Response[proto.NotifyContainerStoppedResponse], error) {
	id, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetId(), err)
	}

	_, err = mediatr.Send[commands.NotifyContainerStoppedResult](ctx, s.mediator, commands.NotifyContainerStoppedCommand{
		ID:              id,
		UnixTimestampMs: req.Msg.GetUnixTimestampMs(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.NotifyContainerStoppedResponse{}), nil
}

func (s *ContainerServiceServer) NotifyContainerRestarted(ctx context.Context, req *connect.Request[proto.NotifyContainerRestartedRequest]) (*connect.Response[proto.NotifyContainerRestartedResponse], error) {
	id, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetId(), err)
	}

	_, err = mediatr.Send[commands.NotifyContainerRestartedResult](ctx, s.mediator, commands.NotifyContainerRestartedCommand{
		ID:              id,
		UnixTimestampMs: req.Msg.GetUnixTimestampMs(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.NotifyContainerRestartedResponse{}), nil
}
