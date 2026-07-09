package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/pointer"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/The127/ioc"
	"github.com/google/uuid"
	"google.golang.org/grpc"
)

type ImagesServiceServer struct {
	northbound.UnimplementedImagesServiceServer
	storagePath string
	tempPath    string
}

func NewImagesServiceServer(storagePath string, tempPath string) *ImagesServiceServer {
	return &ImagesServiceServer{
		storagePath: storagePath,
		tempPath:    tempPath,
	}
}

func (s *ImagesServiceServer) CreateImageFromUpload(bidi grpc.BidiStreamingServer[northbound.CreateImageFromUploadRequest, northbound.CreateImageFromUploadResponse]) error {
	scope := interceptors.GetScope(bidi.Context())
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(bidi.Context())
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	var metadata *northbound.ImageMetadata

	err = os.MkdirAll(s.tempPath, 0600)
	if err != nil {
		return err
	}

	err = os.MkdirAll(s.storagePath, 0600)
	if err != nil {
		return err
	}

	id := uuid.New()
	tempPath := s.makeTempPath(id)
	f, err := os.OpenFile(tempPath, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}

	var closed, moved bool
	defer func() {
		if !closed {
			err := f.Close()
			if err != nil {
				logging.FromContext(bidi.Context()).With("err", err).Warn("failed to close temp file")
			}
		}

		if !moved {
			err := os.Remove(tempPath)
			if err != nil {
				logging.FromContext(bidi.Context()).With("err", err).Warnf("failed to remove temp file %s", tempPath)
			}
		}
	}()

	hasher := sha256.New()
	writer := io.MultiWriter(hasher, f)
	var currentBytes uint64 = 0
	size := pointer.To[uint64](0)

	for {
		msg, err := bidi.Recv()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return err
		}

		if metadata == nil {
			if msg.Metadata == nil {
				return fmt.Errorf("metadata is required in first message")
			}

			metadata = msg.Metadata
			size = metadata.Size
		} else if msg.Metadata != nil {
			return fmt.Errorf("metadata is only allowed in first message")
		}

		if msg.Data != nil {
			numBytes, err := writer.Write(msg.Data)
			if err != nil {
				return err
			}

			currentBytes += uint64(numBytes)
		}

		err = bidi.Send(&northbound.CreateImageFromUploadResponse{
			ProgressBytes: currentBytes,
			TotalBytes:    size,
		})
		if err != nil {
			return err
		}
	}

	f.Close()
	closed = true

	if metadata == nil {
		return fmt.Errorf("no messages received")
	}

	if size != nil {
		if *size != currentBytes {
			return fmt.Errorf("wrong size, expected %d but got %d", *size, currentBytes)
		}
	} else {
		size = pointer.To(currentBytes)
	}

	hash := hasher.Sum(nil)

	if metadata.Sha256 != nil {
		expectedHash, err := hex.DecodeString(*metadata.Sha256)
		if err != nil {
			return err
		}

		if !bytes.Equal(expectedHash, hash) {
			return fmt.Errorf("uploaded file has hash %q but expected hash %q", hash, expectedHash)
		}
	}

	hexHash := hex.EncodeToString(hash)

	destPath := s.makeStoragePath(hexHash)
	err = os.MkdirAll(path.Dir(destPath), 0600)
	if err != nil {
		return err
	}

	err = os.Rename(tempPath, s.makeStoragePath(hexHash))
	if err != nil {
		return err
	}

	moved = true

	dbContext.Images().Insert(repositories.NewImage(
		id,
		hexHash,
		mapImageTypeFromProto(metadata.Type),
		metadata.Name,
		metadata.Description,
		nil,
		*size,
	))
	err = dbContext.SaveChanges(bidi.Context())
	if err != nil {
		return err
	}

	err = bidi.Send(&northbound.CreateImageFromUploadResponse{
		ProgressBytes: currentBytes,
		TotalBytes:    size,
		Sha256:        &hexHash,
	})
	if err != nil {
		return err
	}

	return nil
}

func mapImageTypeFromProto(imageType northbound.ImageType) repositories.ImageType {
	switch imageType {
	case northbound.ImageType_VmImage:
		return repositories.ImageTypeVmImage
	case northbound.ImageType_MicroVmRootFs:
		return repositories.ImageTypeMicroVmRootFs
	case northbound.ImageType_MicroVmKernel:
		return repositories.ImageTypeMicroVmKernel
	case northbound.ImageType_ContainerImage:
		return repositories.ImageTypeContainerImage
	default:
		panic(fmt.Sprintf("unknown image type %q", imageType))
	}
}

func mapImageTypeToProto(imageType repositories.ImageType) northbound.ImageType {
	switch imageType {
	case repositories.ImageTypeVmImage:
		return northbound.ImageType_VmImage
	default:
		panic(fmt.Sprintf("unknown image type %q", imageType))
	}
}

func (s *ImagesServiceServer) makeStoragePath(sha256 string) string {
	first := sha256[0:2]
	second := sha256[2:4]
	return path.Join(s.storagePath, first, second, sha256)
}

func (s *ImagesServiceServer) makeTempPath(id uuid.UUID) string {
	return path.Join(s.tempPath, id.String())
}

func (s *ImagesServiceServer) CreateImageFromUrl(
	req *northbound.CreateImageFromUrlRequest,
	resp grpc.ServerStreamingServer[northbound.CreateImageFromUrlResponse],
) error {
	switch {
	case strings.HasPrefix(req.Source, "oci://"):
		return s.createImageFromOciUrl(req, resp)
	default:
		return s.createImageFromHttpUrl(req, resp)
	}
}

func (s *ImagesServiceServer) createImageFromHttpUrl(
	req *northbound.CreateImageFromUrlRequest,
	resp grpc.ServerStreamingServer[northbound.CreateImageFromUrlResponse],
) error {
	scope := interceptors.GetScope(resp.Context())
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(resp.Context())
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	err = os.MkdirAll(s.tempPath, 0600)
	if err != nil {
		return err
	}

	err = os.MkdirAll(s.storagePath, 0600)
	if err != nil {
		return err
	}

	id := uuid.New()
	tempPath := s.makeTempPath(id)
	f, err := os.OpenFile(tempPath, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}

	var closed, moved bool
	defer func() {
		if !closed {
			err := f.Close()
			if err != nil {
				logging.FromContext(resp.Context()).With("err", err).Warn("failed to close temp file")
			}
		}

		if !moved {
			err := os.Remove(tempPath)
			if err != nil {
				logging.FromContext(resp.Context()).With("err", err).Warnf("failed to remove temp file %s", tempPath)
			}
		}
	}()

	size := req.Metadata.Size
	var currentBytes uint64 = 0

	hasher := sha256.New()
	counter := &callbackWriter{
		cb: func(p []byte) error {
			currentBytes += uint64(len(p))
			return resp.Send(&northbound.CreateImageFromUrlResponse{
				ProgressBytes: currentBytes,
				TotalBytes:    size,
			})
		},
	}
	writer := io.MultiWriter(hasher, counter, f)

	res, err := http.Get(req.Source)
	if err != nil {
		return err
	}

	defer res.Body.Close()

	if res.StatusCode != 200 {
		return fmt.Errorf("unexpected status code %d", res.StatusCode)
	}

	if res.ContentLength != -1 {
		if size == nil {
			size = pointer.To(uint64(res.ContentLength))
		} else if *size != uint64(res.ContentLength) {
			return fmt.Errorf("wrong size, expected %d but got %d", *size, res.ContentLength)
		}
	}

	_, err = io.Copy(writer, res.Body)
	if err != nil {
		return err
	}

	f.Close()
	closed = true

	if size != nil {
		if *size != currentBytes {
			return fmt.Errorf("wrong size, expected %d but got %d", *size, currentBytes)
		}
	} else {
		size = pointer.To(currentBytes)
	}

	hash := hasher.Sum(nil)

	if req.Metadata.Sha256 != nil {
		expectedHash, err := hex.DecodeString(*req.Metadata.Sha256)
		if err != nil {
			return err
		}

		if !bytes.Equal(expectedHash, hash) {
			return fmt.Errorf("uploaded file has hash %q but expected hash %q", hash, expectedHash)
		}
	}

	hexHash := hex.EncodeToString(hash)

	destPath := s.makeStoragePath(hexHash)
	err = os.MkdirAll(path.Dir(destPath), 0600)
	if err != nil {
		return err
	}

	err = os.Rename(tempPath, s.makeStoragePath(hexHash))
	if err != nil {
		return err
	}

	moved = true

	dbContext.Images().Insert(repositories.NewImage(
		id,
		hexHash,
		mapImageTypeFromProto(req.Metadata.Type),
		req.Metadata.Name,
		req.Metadata.Description,
		nil,
		*size,
	))
	err = dbContext.SaveChanges(resp.Context())
	if err != nil {
		return err
	}

	err = resp.Send(&northbound.CreateImageFromUrlResponse{
		ProgressBytes: currentBytes,
		TotalBytes:    size,
		Sha256:        &hexHash,
	})
	if err != nil {
		return err
	}

	return nil

}

func (s *ImagesServiceServer) createImageFromOciUrl(
	req *northbound.CreateImageFromUrlRequest,
	resp grpc.ServerStreamingServer[northbound.CreateImageFromUrlResponse],
) error {
	ref, err := parseOciRef(req.Source)
	if err != nil {
		return err
	}

}

type ociRef struct {
	registry   string
	repository string
	version    string
}

var ociRepositoryOverrides = map[string]string{
	"docker.io": "registry-1.docker.io",
}

func parseOciRef(url string) (ociRef, error) {
	url, ok := strings.CutPrefix(url, "oci://")
	if !ok {
		return ociRef{}, fmt.Errorf("not an oci url: %q", url)
	}

	parts := strings.SplitN(url, "/", 2)
	if len(parts) < 2 {
		return ociRef{}, fmt.Errorf("invalid oci url")
	}

	var ref ociRef

	ref.registry = parts[0]
	if override, ok := ociRepositoryOverrides[ref.registry]; ok {
		ref.registry = override
	}

	parts = strings.SplitN(parts[1], ":", 2)
	ref.repository = parts[0]

	if len(parts) < 2 {
		ref.version = "latest"
	} else {
		ref.version = parts[1]
	}

	return ref, nil
}

type callbackWriter struct {
	cb func([]byte) error
}

func (w *callbackWriter) Write(p []byte) (int, error) {
	err := w.cb(p)
	return len(p), err
}

func (s *ImagesServiceServer) ListImages(ctx context.Context, req *northbound.ListImagesRequest) (*northbound.ListImagesResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	images, err := dbContext.Images().List(ctx, repositories.NewImageFilter())
	if err != nil {
		return nil, err
	}

	resp := &northbound.ListImagesResponse{}

	for _, image := range images {
		resp.Images = append(resp.Images, &northbound.ImageInfo{
			Type:        mapImageTypeToProto(image.GetType()),
			Size:        image.GetSize(),
			Name:        image.GetName(),
			Description: image.GetDescription(),
			Sha256:      image.GetSha256(),
		})
	}

	return resp, nil
}

func (s *ImagesServiceServer) DeleteImage(ctx context.Context, req *northbound.DeleteImageRequest) (*northbound.DeleteImageResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	image, err := dbContext.Images().First(ctx, repositories.NewImageFilter().WithIdentifier(req.GetIdentifier()))
	if err != nil {
		return nil, err
	}

	dbContext.Images().Delete(image)
	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, err
	}

	err = os.Remove(s.makeStoragePath(image.GetSha256()))
	if err != nil {
		return nil, err
	}

	return &northbound.DeleteImageResponse{}, nil
}
