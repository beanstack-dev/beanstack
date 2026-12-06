package management

import (
	proto "beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	"beanstack/api/storagemanager"
	protoTypes "beanstack/api/types"
	"beanstack/api/volumeservice"
	"beanstack/internal/agent/config"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type realizedVolume struct {
	Serial      string
	Path        string
	Content     protoTypes.VolumeContent
	Destination string
}

func realizeVolumes(ctx context.Context, volumes []*protoTypes.VmVolumeInfo) ([]realizedVolume, error) {
	if len(volumes) == 0 {
		return nil, nil
	}

	conn, err := grpc.NewClient(config.C.StorageManagerAPI, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, fmt.Errorf("creating storage manager grpc client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "storage manager connection")

	client := storagemanager.NewStorageServiceClient(conn)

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

		response, err := client.RealizeVolume(ctx, request)
		if err != nil {
			return nil, fmt.Errorf("calling storage manager to realize volume %s: %w", volume.GetVolumeId(), err)
		}

		realized = append(realized, realizedVolume{
			Serial:      volume.GetSerial(),
			Path:        response.GetPath(),
			Content:     volume.GetContent(),
			Destination: volume.GetDestination(),
		})
	}

	return realized, nil
}

type VolumeServiceServer struct {
	managementconnect.UnimplementedVolumeServiceHandler
}

func NewVolumeServiceServer() *VolumeServiceServer {
	return &VolumeServiceServer{}
}

func (s *VolumeServiceServer) CreateVolume(ctx context.Context, req *connect.Request[proto.CreateVolumeRequest]) (*connect.Response[proto.CreateVolumeResponse], error) {
	volumeID, err := uuid.Parse(req.Msg.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", volumeID))

	conn, err := grpc.NewClient(config.C.VolumeServiceAPI, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, fmt.Errorf("creating volume service grpc client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "volume service connection")

	client := volumeservice.NewVolumeServiceClient(conn)

	_, err = client.CreateVolume(ctx, &volumeservice.CreateVolumeRequest{
		Id:        req.Msg.GetId(),
		PoolId:    req.Msg.GetPoolId(),
		SizeBytes: req.Msg.GetSizeBytes(),
		Content:   req.Msg.GetContent(),
	})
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

	conn, err := grpc.NewClient(config.C.VolumeServiceAPI, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return nil, fmt.Errorf("creating volume service grpc client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "volume service connection")

	client := volumeservice.NewVolumeServiceClient(conn)

	_, err = client.DeleteVolume(ctx, &volumeservice.DeleteVolumeRequest{
		Id:     req.Msg.GetId(),
		PoolId: req.Msg.GetPoolId(),
	})
	if err != nil {
		return nil, fmt.Errorf("calling volume service to delete volume: %w", err)
	}

	return connect.NewResponse(&proto.DeleteVolumeResponse{}), nil
}
