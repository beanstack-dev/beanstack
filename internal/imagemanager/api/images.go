package api

import (
	"beanstack/api/imagemanager"
	"beanstack/internal/imagemanager/images"
	"context"
	"fmt"
)

type ImageServiceServer struct {
	imagemanager.UnimplementedImageServiceServer
}

func NewImageServiceServer() *ImageServiceServer {
	return &ImageServiceServer{}
}

func (s *ImageServiceServer) EnsureOciImage(ctx context.Context, req *imagemanager.EnsureOciImageRequest) (*imagemanager.EnsureOciImageResponse, error) {
	var source images.Source
	switch src := req.Source.(type) {
	case *imagemanager.EnsureOciImageRequest_OciRef:
		source = images.NewOciSource(src.OciRef)

	default:
		return nil, fmt.Errorf("unknown source type: %T", src)
	}

	artifact, err := images.OciManagerInstance.EnsureExists(ctx, &images.OciImageRef{
		Source: source,
	})
	if err != nil {
		return nil, fmt.Errorf("ensuring oci image exists: %w", err)
	}

	return &imagemanager.EnsureOciImageResponse{
		Path: artifact.Path,
	}, nil
}

func (s *ImageServiceServer) EnsureQcow2Image(ctx context.Context, req *imagemanager.EnsureQcow2ImageRequest) (*imagemanager.EnsureQcow2ImageResponse, error) {
	var source images.Source
	switch src := req.Source.(type) {
	case *imagemanager.EnsureQcow2ImageRequest_LocalPath:
		source = images.NewLocalSource(src.LocalPath)

	case *imagemanager.EnsureQcow2ImageRequest_Url:
		source = images.NewRemoteSource(src.Url)

	default:
		return nil, fmt.Errorf("unknown source type: %T", src)
	}

	artifact, err := images.Qcow2ManagerInstance.EnsureExists(ctx, &images.Qcow2Ref{
		Source: source,
	})
	if err != nil {
		return nil, fmt.Errorf("ensuring qcow2 image exists: %w", err)
	}

	return &imagemanager.EnsureQcow2ImageResponse{
		Path: artifact.Path,
	}, nil
}

func (s *ImageServiceServer) EnsureMicroVmImage(ctx context.Context, req *imagemanager.EnsureMicroVmImageRequest) (*imagemanager.EnsureMicroVmImageResponse, error) {
	var rootfsSource images.Source
	switch src := req.RootfsSource.(type) {
	case *imagemanager.EnsureMicroVmImageRequest_RootfsOciRef:
		ociArtifact, err := images.OciManagerInstance.EnsureExists(ctx, &images.OciImageRef{
			Source: images.NewOciSource(src.RootfsOciRef),
		})
		if err != nil {
			return nil, fmt.Errorf("ensuring oci image exists: %w", err)
		}
		rootfsSource = images.NewOciSource(ociArtifact.Path)

	case *imagemanager.EnsureMicroVmImageRequest_RootfsLocalPath:
		rootfsSource = images.NewLocalSource(src.RootfsLocalPath)

	case *imagemanager.EnsureMicroVmImageRequest_RootfsUrl:
		rootfsSource = images.NewRemoteSource(src.RootfsUrl)

	default:
		return nil, fmt.Errorf("unknown rootfs source type: %T", src)
	}

	rootFsArtifact, err := images.RootFsManagerInstance.EnsureExists(ctx, &images.RootFsRef{
		Source: rootfsSource,
	})
	if err != nil {
		return nil, fmt.Errorf("ensuring rootfs image exists: %w", err)
	}

	var kernelSource images.Source
	switch src := req.KernelSource.(type) {
	case *imagemanager.EnsureMicroVmImageRequest_KernelLocalPath:
		kernelSource = images.NewLocalSource(src.KernelLocalPath)

	case *imagemanager.EnsureMicroVmImageRequest_KernelUrl:
		kernelSource = images.NewRemoteSource(src.KernelUrl)

	default:
		return nil, fmt.Errorf("unknown kernel source type: %T", src)
	}

	kernelArtifact, err := images.KernelManagerInstance.EnsureExists(ctx, &images.KernelRef{
		Source: kernelSource,
	})
	if err != nil {
		return nil, fmt.Errorf("ensuring kernel image exists: %w", err)
	}

	return &imagemanager.EnsureMicroVmImageResponse{
		RootfsPath: rootFsArtifact.Path,
		KernelPath: kernelArtifact.Path,
	}, nil
}
