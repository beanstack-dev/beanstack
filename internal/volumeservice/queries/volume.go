package queries

import (
	"beanstack/internal/volumeservice/models"
	"context"
	"fmt"
	"os"

	"github.com/google/uuid"
)

type GetVolumeQuery struct {
	VolumeID uuid.UUID
	PoolID   uuid.UUID
}

type GetVolumeResult struct {
	Path string
}

type GetVolumeHandler struct {
	volumeStorageDirectory string
}

func NewGetVolumeHandler(volumeStorageDirectory string) *GetVolumeHandler {
	return &GetVolumeHandler{
		volumeStorageDirectory: volumeStorageDirectory,
	}
}

func (h *GetVolumeHandler) Handle(_ context.Context, query GetVolumeQuery) (GetVolumeResult, error) {
	path := models.VolumePath(h.volumeStorageDirectory, query.PoolID, query.VolumeID)

	_, err := os.Stat(path)
	if os.IsNotExist(err) {
		return GetVolumeResult{}, fmt.Errorf("%w: %s", models.ErrVolumeNotFound, query.VolumeID)
	}

	if err != nil {
		return GetVolumeResult{}, fmt.Errorf("checking volume path: %w", err)
	}

	return GetVolumeResult{Path: path}, nil
}
