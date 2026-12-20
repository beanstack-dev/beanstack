package management

import (
	proto "beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	"beanstack/internal/agent/commands"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/mediatr"
	"github.com/google/uuid"
)

type VolumeServiceServer struct {
	managementconnect.UnimplementedVolumeServiceHandler
	mediator mediatr.Mediator
}

func NewVolumeServiceServer(mediator mediatr.Mediator) *VolumeServiceServer {
	return &VolumeServiceServer{mediator: mediator}
}

func (s *VolumeServiceServer) CreateVolume(ctx context.Context, req *connect.Request[proto.CreateVolumeRequest]) (*connect.Response[proto.CreateVolumeResponse], error) {
	volumeID, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetId(), err)
	}

	_, err = mediatr.Send[commands.CreateVolumeResult](ctx, s.mediator, commands.CreateVolumeCommand{
		ID:        volumeID,
		PoolID:    req.Msg.GetPoolId(),
		SizeBytes: req.Msg.GetSizeBytes(),
		Content:   req.Msg.GetContent(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.CreateVolumeResponse{}), nil
}

func (s *VolumeServiceServer) DeleteVolume(ctx context.Context, req *connect.Request[proto.DeleteVolumeRequest]) (*connect.Response[proto.DeleteVolumeResponse], error) {
	volumeID, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetId(), err)
	}

	_, err = mediatr.Send[commands.DeleteVolumeResult](ctx, s.mediator, commands.DeleteVolumeCommand{
		ID:     volumeID,
		PoolID: req.Msg.GetPoolId(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&proto.DeleteVolumeResponse{}), nil
}
