package api

import (
	"beanstack/api/storagemanager"
	storagemgr "beanstack/internal/storagemanager/manager"
	"context"
	"fmt"

	"github.com/google/uuid"
)

type StorageServiceServer struct {
	storagemanager.UnimplementedStorageServiceServer

	manager storagemgr.Manager
}

func NewStorageServiceServer(manager storagemgr.Manager) *StorageServiceServer {
	return &StorageServiceServer{
		manager: manager,
	}
}

func realizeDriverOptionsOf(driver any) (storagemgr.VolumeDriverOptions, error) {
	switch driver.(type) {
	case *storagemanager.RealizeVolumeRequest_Local:
		return storagemgr.LocalVolumeDriverOptions{}, nil

	default:
		return nil, fmt.Errorf("unknown volume driver: %T", driver)
	}
}

func releaseDriverOptionsOf(driver any) (storagemgr.VolumeDriverOptions, error) {
	switch driver.(type) {
	case *storagemanager.ReleaseVolumeRequest_Local:
		return storagemgr.LocalVolumeDriverOptions{}, nil

	default:
		return nil, fmt.Errorf("unknown volume driver: %T", driver)
	}
}

func (s *StorageServiceServer) RealizeVolume(ctx context.Context, req *storagemanager.RealizeVolumeRequest) (*storagemanager.RealizeVolumeResponse, error) {
	volumeID, err := uuid.Parse(req.GetVolumeId())
	if err != nil {
		return nil, fmt.Errorf("parsing volume id: %w", err)
	}

	poolID, err := uuid.Parse(req.GetPoolId())
	if err != nil {
		return nil, fmt.Errorf("parsing pool id: %w", err)
	}

	options, err := realizeDriverOptionsOf(req.GetDriver())
	if err != nil {
		return nil, err
	}

	path, err := s.manager.RealizeVolume(ctx, poolID, volumeID, options)
	if err != nil {
		return nil, fmt.Errorf("realizing volume: %w", err)
	}

	return &storagemanager.RealizeVolumeResponse{
		Path: path,
	}, nil
}

func (s *StorageServiceServer) ReleaseVolume(ctx context.Context, req *storagemanager.ReleaseVolumeRequest) (*storagemanager.ReleaseVolumeResponse, error) {
	volumeID, err := uuid.Parse(req.GetVolumeId())
	if err != nil {
		return nil, fmt.Errorf("parsing volume id: %w", err)
	}

	poolID, err := uuid.Parse(req.GetPoolId())
	if err != nil {
		return nil, fmt.Errorf("parsing pool id: %w", err)
	}

	options, err := releaseDriverOptionsOf(req.GetDriver())
	if err != nil {
		return nil, err
	}

	err = s.manager.ReleaseVolume(ctx, poolID, volumeID, options)
	if err != nil {
		return nil, fmt.Errorf("releasing volume: %w", err)
	}

	return &storagemanager.ReleaseVolumeResponse{}, nil
}
