package management

import (
	"beanstack/api/storagemanager"
	"beanstack/api/storagemanager/storagemanagerconnect"
	protoTypes "beanstack/api/types"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
	"context"
	"fmt"

	"connectrpc.com/connect"
)

type realizedVolume struct {
	Serial      string
	Path        string
	Content     protoTypes.VolumeContent
	Destination string
}

func realizeVolumes(ctx context.Context, storageManagerAPI string, volumes []*protoTypes.VmVolumeInfo) ([]realizedVolume, error) {
	if len(volumes) == 0 {
		return nil, nil
	}

	conn, err := network.NewConnectConn(storageManagerAPI, nil)
	if err != nil {
		return nil, fmt.Errorf("creating storage manager client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "storage manager connection")

	client := storagemanagerconnect.NewStorageServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	realized := make([]realizedVolume, 0, len(volumes))
	for _, volume := range volumes {
		request := &storagemanager.RealizeVolumeRequest{
			VolumeId: volume.GetVolumeId(),
			PoolId:   volume.GetPoolId(),
		}

		switch volume.GetDriver().(type) {
		case *protoTypes.VmVolumeInfo_Local:
			request.Driver = &storagemanager.RealizeVolumeRequest_Local{Local: &protoTypes.LocalVolumeDriver{}}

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
