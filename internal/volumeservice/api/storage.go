package api

import (
	"beanstack/api/volumeservice"
	volumemgr "beanstack/internal/volumeservice/manager"
	"context"
	"fmt"

	"github.com/google/uuid"
)

type StorageServiceServer struct {
	volumeservice.UnimplementedStorageServiceServer

	manager volumemgr.Manager
}

func NewStorageServiceServer(manager volumemgr.Manager) *StorageServiceServer {
	return &StorageServiceServer{
		manager: manager,
	}
}

func volumeContentOf(content volumeservice.VolumeContent) (volumemgr.VolumeContent, error) {
	switch content {
	case volumeservice.VolumeContent_VolumeContentBlock:
		return volumemgr.VolumeContentBlock, nil

	case volumeservice.VolumeContent_VolumeContentFilesystem:
		return volumemgr.VolumeContentFilesystem, nil

	default:
		return "", fmt.Errorf("unknown volume content: %s", content)
	}
}

func (s *StorageServiceServer) CreateVolume(ctx context.Context, req *volumeservice.CreateVolumeRequest) (*volumeservice.CreateVolumeResponse, error) {
	volumeId, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, fmt.Errorf("parsing volume id: %w", err)
	}

	poolId, err := uuid.Parse(req.GetPoolId())
	if err != nil {
		return nil, fmt.Errorf("parsing pool id: %w", err)
	}

	content, err := volumeContentOf(req.GetContent())
	if err != nil {
		return nil, err
	}

	path, err := s.manager.CreateVolume(poolId, volumeId, req.GetSizeBytes(), content)
	if err != nil {
		return nil, fmt.Errorf("creating volume: %w", err)
	}

	return &volumeservice.CreateVolumeResponse{
		Path: path,
	}, nil
}

func (s *StorageServiceServer) DeleteVolume(ctx context.Context, req *volumeservice.DeleteVolumeRequest) (*volumeservice.DeleteVolumeResponse, error) {
	volumeId, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, fmt.Errorf("parsing volume id: %w", err)
	}

	poolId, err := uuid.Parse(req.GetPoolId())
	if err != nil {
		return nil, fmt.Errorf("parsing pool id: %w", err)
	}

	err = s.manager.DeleteVolume(poolId, volumeId)
	if err != nil {
		return nil, fmt.Errorf("deleting volume: %w", err)
	}

	return &volumeservice.DeleteVolumeResponse{}, nil
}
