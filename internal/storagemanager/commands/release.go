package commands

import (
	"beanstack/internal/storagemanager/models"
	"context"
	"fmt"

	"github.com/google/uuid"
)

type ReleaseVolumeCommand struct {
	VolumeID uuid.UUID
	PoolID   uuid.UUID
	Driver   models.VolumeDriver
}

type ReleaseVolumeResult struct{}

type ReleaseVolumeHandler struct{}

func NewReleaseVolumeHandler() *ReleaseVolumeHandler {
	return &ReleaseVolumeHandler{}
}

func (h *ReleaseVolumeHandler) Handle(_ context.Context, command ReleaseVolumeCommand) (ReleaseVolumeResult, error) {
	switch command.Driver {
	case models.VolumeDriverLocal:
		return ReleaseVolumeResult{}, nil

	default:
		return ReleaseVolumeResult{}, fmt.Errorf("unknown volume driver: %q", command.Driver)
	}
}
