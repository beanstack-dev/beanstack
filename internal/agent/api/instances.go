package api

import (
	"beanstack/internal/agent/api/proto"
	"context"

	"github.com/google/uuid"
)

type InstanceServiceServer struct {
	proto.UnimplementedInstanceServiceServer
}

func NewInstanceServiceServer() *InstanceServiceServer {
	return &InstanceServiceServer{}
}

func (s *InstanceServiceServer) CreateInstance(ctx context.Context, req *proto.CreateInstanceRequest) (*proto.CreateInstanceResponse, error) {
	return &proto.CreateInstanceResponse{
		InstanceId: uuid.New().String(),
	}, nil
}
