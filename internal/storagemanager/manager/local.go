package manager

import (
	"beanstack/api/volumeservice"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type localDriver struct {
	volumeServiceApi string
}

func (d *localDriver) Realize(ctx context.Context, poolId uuid.UUID, volumeId uuid.UUID) (string, error) {
	conn, err := grpc.NewClient(d.volumeServiceApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return "", fmt.Errorf("creating volume service grpc client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "volume service connection")

	client := volumeservice.NewVolumeServiceClient(conn)

	response, err := client.GetVolume(ctx, &volumeservice.GetVolumeRequest{
		Id:     volumeId.String(),
		PoolId: poolId.String(),
	})
	if err != nil {
		return "", fmt.Errorf("calling volume service to get volume: %w", err)
	}

	return response.GetPath(), nil
}

func (d *localDriver) Release(ctx context.Context, poolId uuid.UUID, volumeId uuid.UUID) error {
	return nil
}
