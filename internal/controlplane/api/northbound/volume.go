package northbound

import (
	"beanstack/api/controlplane/northbound"
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type VolumeServiceServer struct {
	northbound.UnimplementedVolumeServiceServer
}

func NewVolumeServiceServer() *VolumeServiceServer {
	return &VolumeServiceServer{}
}

func (s *VolumeServiceServer) CreateVolume(ctx context.Context, req *northbound.CreateVolumeRequest) (*northbound.CreateVolumeResponse, error) {
	return nil, status.Error(codes.Unimplemented, "volume creation is not implemented yet")
}

func (s *VolumeServiceServer) DeleteVolume(ctx context.Context, req *northbound.DeleteVolumeRequest) (*northbound.DeleteVolumeResponse, error) {
	return nil, status.Error(codes.Unimplemented, "volume deletion is not implemented yet")
}
