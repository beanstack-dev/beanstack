package api

import (
	"beanstack/api/types"
	"beanstack/api/volumeservice"
	"beanstack/api/volumeservice/volumeserviceconnect"
	"beanstack/internal/volumeservice/commands"
	"beanstack/internal/volumeservice/models"
	"beanstack/internal/volumeservice/queries"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/mediatr"
	"github.com/google/uuid"
)

type VolumeServiceServer struct {
	volumeserviceconnect.UnimplementedVolumeServiceHandler

	mediator mediatr.Mediator
}

func NewVolumeServiceServer(mediator mediatr.Mediator) *VolumeServiceServer {
	return &VolumeServiceServer{
		mediator: mediator,
	}
}

func volumeContentOf(content types.VolumeContent) (models.VolumeContent, error) {
	switch content {
	case types.VolumeContent_VOLUME_CONTENT_BLOCK:
		return models.VolumeContentBlock, nil

	case types.VolumeContent_VOLUME_CONTENT_FILESYSTEM:
		return models.VolumeContentFilesystem, nil

	default:
		return "", fmt.Errorf("unknown volume content: %s", content)
	}
}

func (s *VolumeServiceServer) CreateVolume(ctx context.Context, req *connect.Request[volumeservice.CreateVolumeRequest]) (*connect.Response[volumeservice.CreateVolumeResponse], error) {
	volumeID, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("parsing volume id: %w", err)
	}

	poolID, err := uuid.Parse(req.Msg.GetPoolId())
	if err != nil {
		return nil, fmt.Errorf("parsing pool id: %w", err)
	}

	content, err := volumeContentOf(req.Msg.GetContent())
	if err != nil {
		return nil, err
	}

	result, err := mediatr.Send[commands.CreateVolumeResult](ctx, s.mediator, commands.CreateVolumeCommand{
		VolumeID:  volumeID,
		PoolID:    poolID,
		SizeBytes: req.Msg.GetSizeBytes(),
		Content:   content,
	})
	if err != nil {
		return nil, fmt.Errorf("creating volume: %w", err)
	}

	return connect.NewResponse(&volumeservice.CreateVolumeResponse{
		Path: result.Path,
	}), nil
}

func (s *VolumeServiceServer) GetVolume(ctx context.Context, req *connect.Request[volumeservice.GetVolumeRequest]) (*connect.Response[volumeservice.GetVolumeResponse], error) {
	volumeID, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("parsing volume id: %w", err)
	}

	poolID, err := uuid.Parse(req.Msg.GetPoolId())
	if err != nil {
		return nil, fmt.Errorf("parsing pool id: %w", err)
	}

	result, err := mediatr.Send[queries.GetVolumeResult](ctx, s.mediator, queries.GetVolumeQuery{
		VolumeID: volumeID,
		PoolID:   poolID,
	})
	if err != nil {
		return nil, fmt.Errorf("getting volume: %w", err)
	}

	return connect.NewResponse(&volumeservice.GetVolumeResponse{
		Path: result.Path,
	}), nil
}

func (s *VolumeServiceServer) DeleteVolume(ctx context.Context, req *connect.Request[volumeservice.DeleteVolumeRequest]) (*connect.Response[volumeservice.DeleteVolumeResponse], error) {
	volumeID, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("parsing volume id: %w", err)
	}

	poolID, err := uuid.Parse(req.Msg.GetPoolId())
	if err != nil {
		return nil, fmt.Errorf("parsing pool id: %w", err)
	}

	_, err = mediatr.Send[commands.DeleteVolumeResult](ctx, s.mediator, commands.DeleteVolumeCommand{
		VolumeID: volumeID,
		PoolID:   poolID,
	})
	if err != nil {
		return nil, fmt.Errorf("deleting volume: %w", err)
	}

	return connect.NewResponse(&volumeservice.DeleteVolumeResponse{}), nil
}
