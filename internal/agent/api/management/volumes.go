package management

import (
	proto "beanstack/api/agent/management"
	"beanstack/api/volumeservice"
	"beanstack/internal/agent/config"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type VolumeServiceServer struct {
	proto.UnimplementedVolumeServiceServer
}

func NewVolumeServiceServer() *VolumeServiceServer {
	return &VolumeServiceServer{}
}

func volumeServiceContentOf(content proto.VolumeContent) (volumeservice.VolumeContent, error) {
	switch content {
	case proto.VolumeContent_VolumeContentBlock:
		return volumeservice.VolumeContent_VolumeContentBlock, nil

	case proto.VolumeContent_VolumeContentFilesystem:
		return volumeservice.VolumeContent_VolumeContentFilesystem, nil

	default:
		return 0, fmt.Errorf("unknown volume content: %s", content)
	}
}

func (s *VolumeServiceServer) CreateVolume(ctx context.Context, req *proto.CreateVolumeRequest) (*proto.CreateVolumeResponse, error) {
	volumeId := uuid.MustParse(req.GetId())
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", volumeId))

	content, err := volumeServiceContentOf(req.GetContent())
	if err != nil {
		return nil, err
	}

	conn, err := grpc.NewClient(config.C.VolumeServiceApi, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("creating volume service grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	client := volumeservice.NewStorageServiceClient(conn)
	_, err = client.CreateVolume(ctx, &volumeservice.CreateVolumeRequest{
		Id:        req.GetId(),
		PoolId:    req.GetPoolId(),
		SizeBytes: req.GetSizeBytes(),
		Content:   content,
	})
	if err != nil {
		return nil, fmt.Errorf("calling volume service to create volume: %w", err)
	}

	return &proto.CreateVolumeResponse{}, nil
}

func (s *VolumeServiceServer) DeleteVolume(ctx context.Context, req *proto.DeleteVolumeRequest) (*proto.DeleteVolumeResponse, error) {
	volumeId := uuid.MustParse(req.GetId())
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("volume_id", volumeId))

	conn, err := grpc.NewClient(config.C.VolumeServiceApi, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("creating volume service grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	client := volumeservice.NewStorageServiceClient(conn)
	_, err = client.DeleteVolume(ctx, &volumeservice.DeleteVolumeRequest{
		Id:     req.GetId(),
		PoolId: req.GetPoolId(),
	})
	if err != nil {
		return nil, fmt.Errorf("calling volume service to delete volume: %w", err)
	}

	return &proto.DeleteVolumeResponse{}, nil
}
