package manager

import (
	"beanstack/api/volumeservice"
	"beanstack/api/volumeservice/volumeserviceconnect"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/google/uuid"
)

type localDriver struct {
	volumeServiceAPI string
}

func (d *localDriver) Realize(ctx context.Context, poolID uuid.UUID, volumeID uuid.UUID) (string, error) {
	conn, err := network.NewConnectConn(d.volumeServiceAPI, nil)
	if err != nil {
		return "", fmt.Errorf("creating volume service client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "volume service connection")

	client := volumeserviceconnect.NewVolumeServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	response, err := client.GetVolume(ctx, connect.NewRequest(&volumeservice.GetVolumeRequest{
		Id:     volumeID.String(),
		PoolId: poolID.String(),
	}))
	if err != nil {
		return "", fmt.Errorf("calling volume service to get volume: %w", err)
	}

	return response.Msg.GetPath(), nil
}

func (d *localDriver) Release(_ context.Context, _ uuid.UUID, _ uuid.UUID) error {
	return nil
}
