package management

import (
	proto "beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	"beanstack/api/storagemanager"
	"beanstack/api/storagemanager/storagemanagerconnect"
	protoTypes "beanstack/api/types"
	"beanstack/api/volumeservice"
	"beanstack/api/volumeservice/volumeserviceconnect"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/google/uuid"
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

type VolumeServiceServer struct {
	managementconnect.UnimplementedVolumeServiceHandler

	endpoints Endpoints
}

func NewVolumeServiceServer(endpoints Endpoints) *VolumeServiceServer {
	return &VolumeServiceServer{endpoints: endpoints}
}

func (s *VolumeServiceServer) CreateVolume(ctx context.Context, req *connect.Request[proto.CreateVolumeRequest]) (*connect.Response[proto.CreateVolumeResponse], error) {
	volumeID, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", volumeID))

	conn, err := network.NewConnectConn(s.endpoints.VolumeServiceAPI, nil)
	if err != nil {
		return nil, fmt.Errorf("creating volume service client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "volume service connection")

	client := volumeserviceconnect.NewVolumeServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	_, err = client.CreateVolume(ctx, connect.NewRequest(&volumeservice.CreateVolumeRequest{
		Id:        req.Msg.GetId(),
		PoolId:    req.Msg.GetPoolId(),
		SizeBytes: req.Msg.GetSizeBytes(),
		Content:   req.Msg.GetContent(),
	}))
	if err != nil {
		return nil, fmt.Errorf("calling volume service to create volume: %w", err)
	}

	return connect.NewResponse(&proto.CreateVolumeResponse{}), nil
}

func (s *VolumeServiceServer) DeleteVolume(ctx context.Context, req *connect.Request[proto.DeleteVolumeRequest]) (*connect.Response[proto.DeleteVolumeResponse], error) {
	volumeID, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", volumeID))

	conn, err := network.NewConnectConn(s.endpoints.VolumeServiceAPI, nil)
	if err != nil {
		return nil, fmt.Errorf("creating volume service client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "volume service connection")

	client := volumeserviceconnect.NewVolumeServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	_, err = client.DeleteVolume(ctx, connect.NewRequest(&volumeservice.DeleteVolumeRequest{
		Id:     req.Msg.GetId(),
		PoolId: req.Msg.GetPoolId(),
	}))
	if err != nil {
		return nil, fmt.Errorf("calling volume service to delete volume: %w", err)
	}

	return connect.NewResponse(&proto.DeleteVolumeResponse{}), nil
}
