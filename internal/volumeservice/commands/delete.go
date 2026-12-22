package commands

import (
	"beanstack/internal/volumeservice/models"
	"context"
	"fmt"
	"os"

	"github.com/google/uuid"
)

type DeleteVolumeCommand struct {
	VolumeID uuid.UUID
	PoolID   uuid.UUID
}

type DeleteVolumeResult struct{}

type DeleteVolumeHandler struct {
	volumeStorageDirectory string
}

func NewDeleteVolumeHandler(volumeStorageDirectory string) *DeleteVolumeHandler {
	return &DeleteVolumeHandler{
		volumeStorageDirectory: volumeStorageDirectory,
	}
}

func (h *DeleteVolumeHandler) Handle(_ context.Context, command DeleteVolumeCommand) (DeleteVolumeResult, error) {
	err := os.RemoveAll(models.VolumePath(h.volumeStorageDirectory, command.PoolID, command.VolumeID))
	if err != nil {
		return DeleteVolumeResult{}, fmt.Errorf("removing volume path: %w", err)
	}

	return DeleteVolumeResult{}, nil
}
