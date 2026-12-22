package api

import (
	"beanstack/api/storagemanager"
	"beanstack/api/storagemanager/storagemanagerconnect"
	"beanstack/internal/storagemanager/commands"
	"beanstack/internal/storagemanager/models"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/mediatr"
	"github.com/google/uuid"
)

type StorageServiceServer struct {
	storagemanagerconnect.UnimplementedStorageServiceHandler

	mediator mediatr.Mediator
}

func NewStorageServiceServer(mediator mediatr.Mediator) *StorageServiceServer {
	return &StorageServiceServer{
		mediator: mediator,
	}
}

func realizeDriverOf(driver any) (models.VolumeDriver, error) {
	switch driver.(type) {
	case *storagemanager.RealizeVolumeRequest_Local:
		return models.VolumeDriverLocal, nil

	default:
		return "", fmt.Errorf("unknown volume driver: %T", driver)
	}
}

func releaseDriverOf(driver any) (models.VolumeDriver, error) {
	switch driver.(type) {
	case *storagemanager.ReleaseVolumeRequest_Local:
		return models.VolumeDriverLocal, nil

	default:
		return "", fmt.Errorf("unknown volume driver: %T", driver)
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

	driver, err := realizeDriverOf(req.Msg.GetDriver())
	if err != nil {
		return nil, err
	}

	result, err := mediatr.Send[commands.RealizeVolumeResult](ctx, s.mediator, commands.RealizeVolumeCommand{
		VolumeID: volumeID,
		PoolID:   poolID,
		Driver:   driver,
	})
	if err != nil {
		return nil, fmt.Errorf("realizing volume: %w", err)
	}

	return connect.NewResponse(&storagemanager.RealizeVolumeResponse{
		Path: result.Path,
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

	driver, err := releaseDriverOf(req.Msg.GetDriver())
	if err != nil {
		return nil, err
	}

	_, err = mediatr.Send[commands.ReleaseVolumeResult](ctx, s.mediator, commands.ReleaseVolumeCommand{
		VolumeID: volumeID,
		PoolID:   poolID,
		Driver:   driver,
	})
	if err != nil {
		return nil, fmt.Errorf("releasing volume: %w", err)
	}

	return connect.NewResponse(&storagemanager.ReleaseVolumeResponse{}), nil
}
