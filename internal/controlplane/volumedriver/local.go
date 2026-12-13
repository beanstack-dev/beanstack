package volumedriver

import (
	agent "beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	"beanstack/api/types"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
)

type localDriver struct {
	dp *ioc.DependencyProvider
}

func wireVolumeContentOf(content repositories.VolumeContent) (types.VolumeContent, error) {
	switch content {
	case repositories.VolumeContentBlock:
		return types.VolumeContent_VOLUME_CONTENT_BLOCK, nil

	case repositories.VolumeContentFilesystem:
		return types.VolumeContent_VOLUME_CONTENT_FILESYSTEM, nil

	default:
		return 0, fmt.Errorf("unknown volume content: %s", content)
	}
}

func (d *localDriver) dialNode(ctx context.Context, volume *repositories.Volume) (*network.ConnectConn, error) {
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

	conn, err := network.NewConnectConn(nodeEndpoint, tlsConfigProvider.ClientConfig(node.GetMachineID()))
	if err != nil {
		return nil, fmt.Errorf("creating client: %w", err)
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

	client := managementconnect.NewVolumeServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	_, err = client.CreateVolume(ctx, connect.NewRequest(&agent.CreateVolumeRequest{
		Id:        volume.GetID().String(),
		PoolId:    pool.GetID().String(),
		SizeBytes: volume.GetSizeBytes(),
		Content:   content,
	}))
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

	client := managementconnect.NewVolumeServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	_, err = client.DeleteVolume(ctx, connect.NewRequest(&agent.DeleteVolumeRequest{
		Id:     volume.GetID().String(),
		PoolId: pool.GetID().String(),
	}))
	if err != nil {
		return fmt.Errorf("calling agent to delete volume: %w", err)
	}

	return nil
}
