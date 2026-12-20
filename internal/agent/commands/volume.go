package commands

import (
	"beanstack/api/storagemanager"
	"beanstack/api/types"
	"beanstack/api/volumeservice"
	"beanstack/internal/agent/services"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/google/uuid"
)

type CreateVolumeCommand struct {
	ID        uuid.UUID
	PoolID    string
	SizeBytes uint64
	Content   types.VolumeContent
}

type CreateVolumeResult struct{}

type CreateVolumeHandler struct {
	endpoints services.Endpoints
}

func NewCreateVolumeHandler(endpoints services.Endpoints) *CreateVolumeHandler {
	return &CreateVolumeHandler{
		endpoints: endpoints,
	}
}

func (h *CreateVolumeHandler) Handle(ctx context.Context, command CreateVolumeCommand) (CreateVolumeResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", command.ID))

	client, conn, err := h.endpoints.VolumeService()
	if err != nil {
		return CreateVolumeResult{}, err
	}
	defer logging.CloseAndLog(ctx, conn, "volume service connection")

	_, err = client.CreateVolume(ctx, connect.NewRequest(&volumeservice.CreateVolumeRequest{
		Id:        command.ID.String(),
		PoolId:    command.PoolID,
		SizeBytes: command.SizeBytes,
		Content:   command.Content,
	}))
	if err != nil {
		return CreateVolumeResult{}, fmt.Errorf("calling volume service to create volume: %w", err)
	}

	return CreateVolumeResult{}, nil
}

type DeleteVolumeCommand struct {
	ID     uuid.UUID
	PoolID string
}

type DeleteVolumeResult struct{}

type DeleteVolumeHandler struct {
	endpoints services.Endpoints
}

func NewDeleteVolumeHandler(endpoints services.Endpoints) *DeleteVolumeHandler {
	return &DeleteVolumeHandler{
		endpoints: endpoints,
	}
}

func (h *DeleteVolumeHandler) Handle(ctx context.Context, command DeleteVolumeCommand) (DeleteVolumeResult, error) {
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", command.ID))

	client, conn, err := h.endpoints.VolumeService()
	if err != nil {
		return DeleteVolumeResult{}, err
	}
	defer logging.CloseAndLog(ctx, conn, "volume service connection")

	_, err = client.DeleteVolume(ctx, connect.NewRequest(&volumeservice.DeleteVolumeRequest{
		Id:     command.ID.String(),
		PoolId: command.PoolID,
	}))
	if err != nil {
		return DeleteVolumeResult{}, fmt.Errorf("calling volume service to delete volume: %w", err)
	}

	return DeleteVolumeResult{}, nil
}

type realizedVolume struct {
	Serial      string
	Path        string
	Content     types.VolumeContent
	Destination string
}

func realizeVolumes(ctx context.Context, endpoints services.Endpoints, volumes []*types.VmVolumeInfo) ([]realizedVolume, error) {
	if len(volumes) == 0 {
		return nil, nil
	}

	client, conn, err := endpoints.StorageManager()
	if err != nil {
		return nil, err
	}
	defer logging.CloseAndLog(ctx, conn, "storage manager connection")

	realized := make([]realizedVolume, 0, len(volumes))
	for _, volume := range volumes {
		request := &storagemanager.RealizeVolumeRequest{
			VolumeId: volume.GetVolumeId(),
			PoolId:   volume.GetPoolId(),
		}

		switch volume.GetDriver().(type) {
		case *types.VmVolumeInfo_Local:
			request.Driver = &storagemanager.RealizeVolumeRequest_Local{Local: &types.LocalVolumeDriver{}}

		default:
			return nil, fmt.Errorf("unknown volume driver: %T", volume.GetDriver())
		}

		response, err := client.RealizeVolume(ctx, connect.NewRequest(request))
		if err != nil {
			return nil, fmt.Errorf("calling storage manager to realize volume %s: %w", volume.GetVolumeId(), err)
		}

		realized = append(realized, realizedVolume{
			Serial:      volume.GetSerial(),
			Path:        response.Msg.GetPath(),
			Content:     volume.GetContent(),
			Destination: volume.GetDestination(),
		})
	}

	return realized, nil
}
