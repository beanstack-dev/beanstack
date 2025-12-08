package northbound

import (
	"beanstack/api/controlplane/northbound"
	"context"
)

type VolumeServiceServer struct {
	northbound.UnimplementedVolumeServiceServer
}

func NewVolumeServiceServer() *VolumeServiceServer {
	return &VolumeServiceServer{}
}

func (s *VolumeServiceServer) CreateVolume(ctx context.Context, req *northbound.CreateVolumeRequest) (*northbound.CreateVolumeResponse, error) {
	return &northbound.CreateVolumeResponse{}, nil
}
