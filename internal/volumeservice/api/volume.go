package api

import (
	"beanstack/api/types"
	"beanstack/api/volumeservice"
	"beanstack/api/volumeservice/volumeserviceconnect"
	volumemgr "beanstack/internal/volumeservice/manager"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/google/uuid"
)

type VolumeServiceServer struct {
	volumeserviceconnect.UnimplementedVolumeServiceHandler

	manager volumemgr.Manager
}

func NewVolumeServiceServer(manager volumemgr.Manager) *VolumeServiceServer {
	return &VolumeServiceServer{
		manager: manager,
	}
}

func volumeContentOf(content types.VolumeContent) (volumemgr.VolumeContent, error) {
	switch content {
	case types.VolumeContent_VOLUME_CONTENT_BLOCK:
		return volumemgr.VolumeContentBlock, nil

	case types.VolumeContent_VOLUME_CONTENT_FILESYSTEM:
		return volumemgr.VolumeContentFilesystem, nil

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

	path, err := s.manager.CreateVolume(ctx, poolID, volumeID, req.Msg.GetSizeBytes(), content)
	if err != nil {
		return nil, fmt.Errorf("creating volume: %w", err)
	}

	return connect.NewResponse(&volumeservice.CreateVolumeResponse{
		Path: path,
	}), nil
}

func (s *VolumeServiceServer) GetVolume(_ context.Context, req *connect.Request[volumeservice.GetVolumeRequest]) (*connect.Response[volumeservice.GetVolumeResponse], error) {
	volumeID, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("parsing volume id: %w", err)
	}

	poolID, err := uuid.Parse(req.Msg.GetPoolId())
	if err != nil {
		return nil, fmt.Errorf("parsing pool id: %w", err)
	}

	path, err := s.manager.GetVolume(poolID, volumeID)
	if err != nil {
		return nil, fmt.Errorf("getting volume: %w", err)
	}

	return connect.NewResponse(&volumeservice.GetVolumeResponse{
		Path: path,
	}), nil
}

func (s *VolumeServiceServer) DeleteVolume(_ context.Context, req *connect.Request[volumeservice.DeleteVolumeRequest]) (*connect.Response[volumeservice.DeleteVolumeResponse], error) {
	volumeID, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("parsing volume id: %w", err)
	}

	poolID, err := uuid.Parse(req.Msg.GetPoolId())
	if err != nil {
		return nil, fmt.Errorf("parsing pool id: %w", err)
	}

	err = s.manager.DeleteVolume(poolID, volumeID)
	if err != nil {
		return nil, fmt.Errorf("deleting volume: %w", err)
	}

	return connect.NewResponse(&volumeservice.DeleteVolumeResponse{}), nil
}
