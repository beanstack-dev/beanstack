package volumedriver

import (
	agent "beanstack/api/agent/management"
	"beanstack/api/types"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/tlsConfig"
	"context"
	"fmt"

	"github.com/The127/ioc"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

type localDriver struct {
	dp *ioc.DependencyProvider
}

func wireVolumeContentOf(content repositories.VolumeContent) (types.VolumeContent, error) {
	switch content {
	case repositories.VolumeContentBlock:
		return types.VolumeContent_VolumeContentBlock, nil

	case repositories.VolumeContentFilesystem:
		return types.VolumeContent_VolumeContentFilesystem, nil

	default:
		return 0, fmt.Errorf("unknown volume content: %s", content)
	}
}

func (d *localDriver) dialNode(ctx context.Context, volume *repositories.Volume) (*grpc.ClientConn, error) {
	if volume.GetNodeID() == nil {
		return nil, fmt.Errorf("volume %s is in a nodelocal pool but has no node", volume.GetID())
	}

	dbFactory := ioc.GetDependency[db.Factory](d.dp)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithID(*volume.GetNodeID()))
	if err != nil {
		return nil, fmt.Errorf("getting node: %w", err)
	}

	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](d.dp)

	nodeEndpoint := fmt.Sprintf("%s:%d", node.GetAddress(), node.GetMgmtPort())

	conn, err := grpc.NewClient(nodeEndpoint, grpc.WithTransportCredentials(credentials.NewTLS(tlsConfigProvider.ClientConfig(node.GetMachineID()))), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, fmt.Errorf("creating grpc client: %w", err)
	}

	return conn, nil
}

func (d *localDriver) Create(ctx context.Context, volume *repositories.Volume, pool *repositories.Pool) error {
	content, err := wireVolumeContentOf(volume.GetContent())
	if err != nil {
		return err
	}

	conn, err := d.dialNode(ctx, volume)
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	client := agent.NewVolumeServiceClient(conn)

	_, err = client.CreateVolume(ctx, &agent.CreateVolumeRequest{
		Id:        volume.GetID().String(),
		PoolId:    pool.GetID().String(),
		SizeBytes: volume.GetSizeBytes(),
		Content:   content,
	})
	if err != nil {
		return fmt.Errorf("calling agent to create volume: %w", err)
	}

	return nil
}

func (d *localDriver) Delete(ctx context.Context, volume *repositories.Volume, pool *repositories.Pool) error {
	conn, err := d.dialNode(ctx, volume)
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	client := agent.NewVolumeServiceClient(conn)

	_, err = client.DeleteVolume(ctx, &agent.DeleteVolumeRequest{
		Id:     volume.GetID().String(),
		PoolId: pool.GetID().String(),
	})
	if err != nil {
		return fmt.Errorf("calling agent to delete volume: %w", err)
	}

	return nil
}
