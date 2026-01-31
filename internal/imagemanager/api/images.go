package api

import (
	"beanstack/api/imagemanager"
	"context"
)

type ImageServiceServer struct {
	imagemanager.UnimplementedImageServiceServer
}

func NewImageServiceServer() *ImageServiceServer {
	return &ImageServiceServer{}
}

func (s *ImageServiceServer) EnsureArtifact(context.Context, *imagemanager.EnsureArtifactRequest) (*imagemanager.EnsureArtifactResponse, error) {
	panic("implement me")
}

func (s *ImageServiceServer) GetArtifact(context.Context, *imagemanager.GetArtifactRequest) (*imagemanager.Artifact, error) {
	panic("implement me")
}

func (s *ImageServiceServer) WatchJob(*imagemanager.Job, imagemanager.ImageService_WatchJobServer) error {
	panic("implement me")
}
