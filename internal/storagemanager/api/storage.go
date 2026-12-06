package api

import (
	"beanstack/api/storagemanager"
	"beanstack/api/storagemanager/storagemanagerconnect"
	storagemgr "beanstack/internal/storagemanager/manager"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/google/uuid"
)

type StorageServiceServer struct {
	storagemanagerconnect.UnimplementedStorageServiceHandler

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

func (s *StorageServiceServer) RealizeVolume(ctx context.Context, req *connect.Request[storagemanager.RealizeVolumeRequest]) (*connect.Response[storagemanager.RealizeVolumeResponse], error) {
	volumeID, err := uuid.Parse(req.Msg.GetVolumeId())
	if err != nil {
		return nil, fmt.Errorf("parsing volume id: %w", err)
	}

	poolID, err := uuid.Parse(req.Msg.GetPoolId())
	if err != nil {
		return nil, fmt.Errorf("parsing pool id: %w", err)
	}

	options, err := realizeDriverOptionsOf(req.Msg.GetDriver())
	if err != nil {
		return nil, err
	}

	path, err := s.manager.RealizeVolume(ctx, poolID, volumeID, options)
	if err != nil {
		return nil, fmt.Errorf("realizing volume: %w", err)
	}

	return connect.NewResponse(&storagemanager.RealizeVolumeResponse{
		Path: path,
	}), nil
}

func (s *StorageServiceServer) ReleaseVolume(ctx context.Context, req *connect.Request[storagemanager.ReleaseVolumeRequest]) (*connect.Response[storagemanager.ReleaseVolumeResponse], error) {
	volumeID, err := uuid.Parse(req.Msg.GetVolumeId())
	if err != nil {
		return nil, fmt.Errorf("parsing volume id: %w", err)
	}

	poolID, err := uuid.Parse(req.Msg.GetPoolId())
	if err != nil {
		return nil, fmt.Errorf("parsing pool id: %w", err)
	}

	options, err := releaseDriverOptionsOf(req.Msg.GetDriver())
	if err != nil {
		return nil, err
	}

	err = s.manager.ReleaseVolume(ctx, poolID, volumeID, options)
	if err != nil {
		return nil, fmt.Errorf("releasing volume: %w", err)
	}

	return connect.NewResponse(&storagemanager.ReleaseVolumeResponse{}), nil
}
