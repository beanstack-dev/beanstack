package api

import (
	"beanstack/api/imagemanager"
)

type ImageServiceServer struct {
	imagemanager.UnimplementedImageServiceServer
}

func NewImageServiceServer() *ImageServiceServer {
	return &ImageServiceServer{}
}
