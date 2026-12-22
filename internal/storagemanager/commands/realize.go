package commands

import (
	"beanstack/api/volumeservice"
	"beanstack/internal/shared/logging"
	"beanstack/internal/storagemanager/models"
	"beanstack/internal/storagemanager/services"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/google/uuid"
)

type RealizeVolumeCommand struct {
	VolumeID uuid.UUID
	PoolID   uuid.UUID
	Driver   models.VolumeDriver
}

type RealizeVolumeResult struct {
	Path string
}

type RealizeVolumeHandler struct {
	endpoints services.Endpoints
}

func NewRealizeVolumeHandler(endpoints services.Endpoints) *RealizeVolumeHandler {
	return &RealizeVolumeHandler{
		endpoints: endpoints,
	}
}

func (h *RealizeVolumeHandler) Handle(ctx context.Context, command RealizeVolumeCommand) (RealizeVolumeResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", command.VolumeID))

	switch command.Driver {
	case models.VolumeDriverLocal:
		return h.realizeLocalVolume(ctx, command.PoolID, command.VolumeID)

	default:
		return RealizeVolumeResult{}, fmt.Errorf("unknown volume driver: %q", command.Driver)
	}
}

func (h *RealizeVolumeHandler) realizeLocalVolume(ctx context.Context, poolID uuid.UUID, volumeID uuid.UUID) (RealizeVolumeResult, error) {
	client, conn, err := h.endpoints.VolumeService()
	if err != nil {
		return RealizeVolumeResult{}, err
	}
	defer logging.CloseAndLog(ctx, conn, "volume service connection")

	response, err := client.GetVolume(ctx, connect.NewRequest(&volumeservice.GetVolumeRequest{
		Id:     volumeID.String(),
		PoolId: poolID.String(),
	}))
	if err != nil {
		return RealizeVolumeResult{}, volumeServiceError("volumeService.GetVolume", err)
	}

	return RealizeVolumeResult{Path: response.Msg.GetPath()}, nil
}
