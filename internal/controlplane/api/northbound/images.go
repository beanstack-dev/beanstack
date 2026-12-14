package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/queries"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/interceptors"
	"context"
	"errors"
	"fmt"
	"io"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/The127/mediatr"
)

type ImagesServiceServer struct {
	northboundconnect.UnimplementedImagesServiceHandler
}

func NewImagesServiceServer() *ImagesServiceServer {
	return &ImagesServiceServer{}
}

func (s *ImagesServiceServer) mediator(ctx context.Context) mediatr.Mediator {
	return ioc.GetDependency[mediatr.Mediator](interceptors.GetScope(ctx))
}

func (s *ImagesServiceServer) CreateImageFromUpload(ctx context.Context, bidi *connect.BidiStream[northbound.CreateImageFromUploadRequest, northbound.CreateImageFromUploadResponse]) error {
	first, err := bidi.Receive()
	if errors.Is(err, io.EOF) {
		return fmt.Errorf("no messages received")
	}

	if err != nil {
		return err
	}

	if first.Metadata == nil {
		return fmt.Errorf("metadata is required in first message")
	}

	metadata, err := imageMetadataOf(first.Metadata)
	if err != nil {
		return err
	}

	result, err := mediatr.Send[commands.CreateImageFromUploadResult](ctx, s.mediator(ctx), commands.CreateImageFromUploadCommand{
		Metadata: metadata,
		Data:     &uploadReader{bidi: bidi, pending: first.Data},
		Progress: func(done uint64, total *uint64) error {
			return bidi.Send(&northbound.CreateImageFromUploadResponse{
				ProgressBytes: done,
				TotalBytes:    total,
			})
		},
	})
	if err != nil {
		return err
	}

	err = bidi.Send(&northbound.CreateImageFromUploadResponse{
		ProgressBytes: result.Size,
		TotalBytes:    &result.Size,
		Sha256:        &result.Sha256,
	})
	if err != nil {
		return err
	}

	return nil
}

type uploadReader struct {
	bidi    *connect.BidiStream[northbound.CreateImageFromUploadRequest, northbound.CreateImageFromUploadResponse]
	pending []byte
}

func (r *uploadReader) Read(p []byte) (int, error) {
	for len(r.pending) == 0 {
		msg, err := r.bidi.Receive()
		// Connect ends a stream with a *connect.Error wrapping io.EOF, but io.Copy
		// only recognises a bare io.EOF (==) as the end and reports anything else.
		if errors.Is(err, io.EOF) {
			return 0, io.EOF
		}

		if err != nil {
			return 0, err
		}

		if msg.Metadata != nil {
			return 0, fmt.Errorf("metadata is only allowed in first message")
		}

		r.pending = msg.Data
	}

	n := copy(p, r.pending)
	r.pending = r.pending[n:]

	return n, nil
}

func imageMetadataOf(metadata *northbound.ImageMetadata) (commands.ImageMetadata, error) {
	imageType, err := mapImageTypeFromProto(metadata.GetType())
	if err != nil {
		return commands.ImageMetadata{}, err
	}

	initMode, err := initModeOf(metadata.GetInitMode())
	if err != nil {
		return commands.ImageMetadata{}, err
	}

	return commands.ImageMetadata{
		Type:        imageType,
		Arch:        metadata.GetArch(),
		Size:        metadata.Size,
		Name:        metadata.Name,
		Description: metadata.Description,
		Sha256:      metadata.Sha256,
		InitMode:    initMode,
	}, nil
}

func initModeOf(mode types.InitMode) (repositories.InitMode, error) {
	switch mode {
	case types.InitMode_INIT_MODE_IMAGE:
		return repositories.InitModeImage, nil

	case types.InitMode_INIT_MODE_BEANSTACK:
		return repositories.InitModeBeanstack, nil

	default:
		return "", fmt.Errorf("unknown init mode: %s", mode)
	}
}

func initModeProtoOf(mode repositories.InitMode) (types.InitMode, error) {
	switch mode {
	case repositories.InitModeImage:
		return types.InitMode_INIT_MODE_IMAGE, nil

	case repositories.InitModeBeanstack:
		return types.InitMode_INIT_MODE_BEANSTACK, nil

	default:
		return 0, fmt.Errorf("unknown init mode: %s", mode)
	}
}

func mapImageTypeFromProto(imageType northbound.ImageType) (repositories.ImageType, error) {
	switch imageType {
	case northbound.ImageType_IMAGE_TYPE_VM:
		return repositories.ImageTypeVMImage, nil
	case northbound.ImageType_IMAGE_TYPE_MICROVM_ROOTFS:
		return repositories.ImageTypeMicroVMRootFs, nil
	case northbound.ImageType_IMAGE_TYPE_MICROVM_KERNEL:
		return repositories.ImageTypeMicroVMKernel, nil
	case northbound.ImageType_IMAGE_TYPE_CONTAINER:
		return repositories.ImageTypeContainerImage, nil
	default:
		return "", fmt.Errorf("unknown image type: %s", imageType)
	}
}

func mapImageTypeToProto(imageType repositories.ImageType) (northbound.ImageType, error) {
	switch imageType {
	case repositories.ImageTypeVMImage:
		return northbound.ImageType_IMAGE_TYPE_VM, nil
	case repositories.ImageTypeMicroVMRootFs:
		return northbound.ImageType_IMAGE_TYPE_MICROVM_ROOTFS, nil
	case repositories.ImageTypeMicroVMKernel:
		return northbound.ImageType_IMAGE_TYPE_MICROVM_KERNEL, nil
	case repositories.ImageTypeContainerImage:
		return northbound.ImageType_IMAGE_TYPE_CONTAINER, nil
	default:
		return 0, fmt.Errorf("unknown image type: %s", imageType)
	}
}

func (s *ImagesServiceServer) CreateImageFromURL(
	ctx context.Context,
	req *connect.Request[northbound.CreateImageFromURLRequest],
	resp *connect.ServerStream[northbound.CreateImageFromURLResponse],
) error {
	metadata, err := imageMetadataOf(req.Msg.GetMetadata())
	if err != nil {
		return err
	}

	result, err := mediatr.Send[commands.CreateImageFromURLResult](ctx, s.mediator(ctx), commands.CreateImageFromURLCommand{
		Source:   req.Msg.GetSource(),
		Metadata: metadata,
		Progress: func(done uint64, total *uint64) error {
			return resp.Send(&northbound.CreateImageFromURLResponse{
				Progress: &northbound.Progress{
					Name:    "downloading",
					Current: done,
					Total:   total,
				},
			})
		},
	})
	if err != nil {
		return err
	}

	err = resp.Send(&northbound.CreateImageFromURLResponse{
		Sha256: &result.Sha256,
	})
	if err != nil {
		return err
	}

	return nil
}

func (s *ImagesServiceServer) ListImages(ctx context.Context, _ *connect.Request[northbound.ListImagesRequest]) (*connect.Response[northbound.ListImagesResponse], error) {
	result, err := mediatr.Send[queries.ListImagesResult](ctx, s.mediator(ctx), queries.ListImagesQuery{})
	if err != nil {
		return nil, err
	}

	resp := &northbound.ListImagesResponse{}

	for _, image := range result.Images {
		imageInfo, err := imageInfoOf(image)
		if err != nil {
			return nil, err
		}

		resp.Images = append(resp.Images, imageInfo)
	}

	return connect.NewResponse(resp), nil
}

func imageInfoOf(image *repositories.Image) (*northbound.ImageInfo, error) {
	initMode, err := initModeProtoOf(image.GetInitMode())
	if err != nil {
		return nil, err
	}

	imageType, err := mapImageTypeToProto(image.GetType())
	if err != nil {
		return nil, err
	}

	return &northbound.ImageInfo{
		Type:        imageType,
		Size:        image.GetSize(),
		Name:        image.GetName(),
		Description: image.GetDescription(),
		Sha256:      image.GetSha256(),
		InitMode:    initMode,
	}, nil
}

func (s *ImagesServiceServer) DeleteImage(ctx context.Context, req *connect.Request[northbound.DeleteImageRequest]) (*connect.Response[northbound.DeleteImageResponse], error) {
	_, err := mediatr.Send[commands.DeleteImageResult](ctx, s.mediator(ctx), commands.DeleteImageCommand{
		Identifier: req.Msg.GetIdentifier(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.DeleteImageResponse{}), nil
}
