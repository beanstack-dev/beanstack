package qemu

import (
	proto "beanstack/api/agent/qemu"
	"context"
)

//goland:noinspection GoNameStartsWithPackageName
type QemuServiceServer struct {
	proto.UnimplementedQemuServiceServer
}

func NewQemuServiceServer() *QemuServiceServer {
	return &QemuServiceServer{}
}

func (s *QemuServiceServer) NotifyAboutQemuManagerRestart(ctx context.Context, req *proto.QemuManagerRestartedRequest) (*proto.QemuManagerRestartedResponse, error) {
	// TODO: implement me
	return &proto.QemuManagerRestartedResponse{}, nil
}
