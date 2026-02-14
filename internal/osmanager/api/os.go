package api

import (
	"beanstack/api/osmanager"
	"context"
)

type OsServiceServer struct {
	osmanager.UnimplementedOsServiceServer
}

func NewOsServiceServer() *OsServiceServer {
	return &OsServiceServer{}
}

func (s *OsServiceServer) GetOsInfo(context.Context, *osmanager.GetOsInfoRequest) (*osmanager.GetOsInfoResponse, error) {
	return &osmanager.GetOsInfoResponse{
		Version: "0.0.1",
	}, nil
}
