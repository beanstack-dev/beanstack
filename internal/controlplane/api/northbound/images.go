package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/pointer"
	"beanstack/oci/archive"
	"beanstack/oci/download"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/google/uuid"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"golang.org/x/sys/unix"
)

type ImagesServiceServer struct {
	northboundconnect.UnimplementedImagesServiceHandler

	storagePath string
	tempPath    string
}

func NewImagesServiceServer(storagePath string, tempPath string) *ImagesServiceServer {
	return &ImagesServiceServer{
		storagePath: storagePath,
		tempPath:    tempPath,
	}
}

func (s *ImagesServiceServer) ensureReady() error {
	err := os.MkdirAll(s.tempPath, 0o700)
	if err != nil {
		return fmt.Errorf("ensuring temp directory: %w", err)
	}

	err = os.MkdirAll(s.storagePath, 0o700)
	if err != nil {
		return fmt.Errorf("ensuring storage directory: %w", err)
	}

	return nil
}

func (s *ImagesServiceServer) CreateImageFromUpload(ctx context.Context, bidi *connect.BidiStream[northbound.CreateImageFromUploadRequest, northbound.CreateImageFromUploadResponse]) error {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	var metadata *northbound.ImageMetadata

	err = s.ensureReady()
	if err != nil {
		return err
	}

	id := uuid.New()
	tempPath := s.makeTempPath(id)

	f, err := os.OpenFile(tempPath, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // The path is the temp directory and an image uuid.
	if err != nil {
		return err
	}

	var closed, moved bool
	defer func() {
		if !closed {
			err := f.Close()
			if err != nil {
				logging.FromContext(ctx).With("err", err).Warn("failed to close temp file")
			}
		}

		if !moved {
			err := os.Remove(tempPath)
			if err != nil {
				logging.FromContext(ctx).With("err", err).Warnf("failed to remove temp file %s", tempPath)
			}
		}
	}()

	hasher := sha256.New()
	writer := io.MultiWriter(hasher, f)

	var currentBytes uint64

	size := pointer.To[uint64](0)

	for {
		msg, err := bidi.Receive()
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

			currentBytes += uint64(numBytes) //nolint:gosec // Read counts are never negative.
		}

		err = bidi.Send(&northbound.CreateImageFromUploadResponse{
			ProgressBytes: currentBytes,
			TotalBytes:    size,
		})
		if err != nil {
			return err
		}
	}

	err = f.Close()
	closed = true

	if err != nil {
		return fmt.Errorf("closing temp file: %w", err)
	}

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

	imageType, err := mapImageTypeFromProto(metadata.Type)
	if err != nil {
		return err
	}

	destPath := s.makeStoragePath(hexHash, imageType)

	err = os.MkdirAll(path.Dir(destPath), 0o700)
	if err != nil {
		return err
	}

	err = os.Rename(tempPath, destPath)
	if err != nil {
		return err
	}

	moved = true

	initMode, err := initModeOf(metadata.GetInitMode())
	if err != nil {
		return err
	}

	dbContext.Images().Insert(repositories.NewImage(
		id,
		hexHash,
		imageType,
		metadata.Arch,
		metadata.Name,
		metadata.Description,
		nil,
		initMode,
		*size,
	))

	err = dbContext.SaveChanges(ctx)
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

func imageStorageFormatDir(imageType repositories.ImageType) string {
	switch imageType {
	case repositories.ImageTypeVMImage:
		return "qcow2"
	case repositories.ImageTypeMicroVMRootFs:
		return "ext4"
	case repositories.ImageTypeMicroVMKernel:
		return "kernel"
	case repositories.ImageTypeContainerImage:
		return "erofs"
	default:
		panic(fmt.Sprintf("unknown image type %q", imageType))
	}
}

func (s *ImagesServiceServer) makeStoragePath(sha256 string, imageType repositories.ImageType) string {
	first := sha256[0:2]
	second := sha256[2:4]

	return path.Join(s.storagePath, imageStorageFormatDir(imageType), first, second, sha256)
}

func (s *ImagesServiceServer) makeTempPath(id uuid.UUID) string {
	return path.Join(s.tempPath, id.String())
}

func (s *ImagesServiceServer) CreateImageFromURL(
	ctx context.Context,
	req *connect.Request[northbound.CreateImageFromURLRequest],
	resp *connect.ServerStream[northbound.CreateImageFromURLResponse],
) error {
	err := s.ensureReady()
	if err != nil {
		return err
	}

	switch {
	case strings.HasPrefix(req.Msg.Source, "oci://"):
		return s.createImageFromOciURL(ctx, req.Msg, resp)
	default:
		return s.createImageFromHTTPURL(ctx, req.Msg, resp)
	}
}

func (s *ImagesServiceServer) createImageFromHTTPURL(
	ctx context.Context,
	req *northbound.CreateImageFromURLRequest,
	resp *connect.ServerStream[northbound.CreateImageFromURLResponse],
) error {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	id := uuid.New()
	tempPath := s.makeTempPath(id)

	f, err := os.OpenFile(tempPath, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // The path is the temp directory and an image uuid.
	if err != nil {
		return err
	}

	var closed, moved bool
	defer func() {
		if !closed {
			err := f.Close()
			if err != nil {
				logging.FromContext(ctx).With("err", err).Warn("failed to close temp file")
			}
		}

		if !moved {
			err := os.Remove(tempPath)
			if err != nil {
				logging.FromContext(ctx).With("err", err).Warnf("failed to remove temp file %s", tempPath)
			}
		}
	}()

	size := req.Metadata.Size

	var currentBytes uint64

	res, err := http.Get(req.Source)
	if err != nil {
		return err
	}

	defer logging.CloseAndLog(ctx, res.Body, "image download response body")

	if res.StatusCode != 200 {
		return fmt.Errorf("unexpected status code %d", res.StatusCode)
	}

	if res.ContentLength != -1 {
		if size == nil {
			size = pointer.To(uint64(res.ContentLength)) //nolint:gosec // ContentLength is -1 or a non-negative size, and -1 is excluded above.
		} else if *size != uint64(res.ContentLength) { //nolint:gosec // ContentLength is -1 or a non-negative size, and -1 is excluded above.
			return fmt.Errorf("wrong size, expected %d but got %d", *size, res.ContentLength)
		}
	}

	reporter := NewHashAndProgressReporter(res.Body, func(progress int64) error {
		currentBytes = uint64(progress) //nolint:gosec // Progress counts bytes read and is never negative.

		return resp.Send(&northbound.CreateImageFromURLResponse{
			Progress: &northbound.Progress{
				Name:    "downloading",
				Current: currentBytes,
				Total:   size,
			},
		})
	})

	_, err = io.Copy(f, reporter)
	if err != nil {
		return err
	}

	err = f.Close()
	closed = true

	if err != nil {
		return fmt.Errorf("closing temp file: %w", err)
	}

	if size != nil {
		if *size != currentBytes {
			return fmt.Errorf("wrong size, expected %d but got %d", *size, currentBytes)
		}
	} else {
		size = pointer.To(currentBytes)
	}

	computedHash := reporter.Hash()

	if req.Metadata.Sha256 != nil {
		expectedHash, err := hex.DecodeString(*req.Metadata.Sha256)
		if err != nil {
			return err
		}

		if !bytes.Equal(expectedHash, computedHash) {
			return fmt.Errorf("uploaded file has hash %q but expected hash %q", computedHash, expectedHash)
		}
	}

	hexHash := hex.EncodeToString(computedHash)

	imageType, err := mapImageTypeFromProto(req.Metadata.Type)
	if err != nil {
		return err
	}

	destPath := s.makeStoragePath(hexHash, imageType)

	err = os.MkdirAll(path.Dir(destPath), 0o700)
	if err != nil {
		return err
	}

	err = os.Rename(tempPath, destPath)
	if err != nil {
		return err
	}

	moved = true

	initMode, err := initModeOf(req.GetMetadata().GetInitMode())
	if err != nil {
		return err
	}

	dbContext.Images().Insert(repositories.NewImage(
		id,
		hexHash,
		imageType,
		req.Metadata.Arch,
		req.Metadata.Name,
		req.Metadata.Description,
		nil,
		initMode,
		*size,
	))

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return err
	}

	err = resp.Send(&northbound.CreateImageFromURLResponse{
		Sha256: &hexHash,
	})
	if err != nil {
		return err
	}

	return nil
}

func (s *ImagesServiceServer) createImageFromOciURL(
	ctx context.Context,
	req *northbound.CreateImageFromURLRequest,
	resp *connect.ServerStream[northbound.CreateImageFromURLResponse],
) error {
	switch req.GetMetadata().GetType() {
	case northbound.ImageType_IMAGE_TYPE_CONTAINER, northbound.ImageType_IMAGE_TYPE_MICROVM_ROOTFS:
		break
	default:
		return fmt.Errorf("unsupported image type for oci download: %s", req.GetMetadata().GetType())
	}

	ref, err := download.ParseImageRef(req.Source)
	if err != nil {
		return err
	}

	id := uuid.New()
	tempDirPath := s.makeTempPath(id)

	err = os.MkdirAll(tempDirPath, 0o700)
	if err != nil {
		return err
	}

	defer func() {
		err = os.RemoveAll(tempDirPath)
		if err != nil {
			logging.Logger.Errorf("removing temp dir: %v\n", err)
			return
		}
	}()

	// start download session
	downloadSession, err := download.NewSession(ctx, ref, logging.FromContext(ctx))
	if err != nil {
		return fmt.Errorf("creating download session: %w", err)
	}

	// download manifest and config
	manifest, computedHash, err := downloadSession.FetchManifest(ctx)
	if err != nil {
		return fmt.Errorf("fetching manifest: %w", err)
	}

	hexHash := hex.EncodeToString(computedHash)

	ociConfig, err := downloadSession.FetchConfig(ctx, manifest.Config.Digest)
	if err != nil {
		return fmt.Errorf("fetching config: %w", err)
	}

	// download layers
	for _, layer := range manifest.Layers {
		err = s.downloadOciLayer(ctx, downloadSession, layer, tempDirPath)
		if err != nil {
			return fmt.Errorf("materializing layer: %w", err)
		}
	}

	// create untar dir
	combinedFsPath := path.Join(tempDirPath, "tmp")

	err = os.Mkdir(combinedFsPath, 0o755)
	if err != nil {
		return fmt.Errorf("creating tmp untar directory: %w", err)
	}

	// untar layers
	for _, layer := range manifest.Layers {
		err = s.untarOciLayer(ctx, layer, tempDirPath)
		if err != nil {
			return fmt.Errorf("untaring layer: %w", err)
		}
	}

	// create fs
	fsSize, err := s.calculateImageSize(combinedFsPath)
	if err != nil {
		return fmt.Errorf("calculating fs size: %w", err)
	}

	var imagePath string

	switch req.GetMetadata().GetType() {
	case northbound.ImageType_IMAGE_TYPE_CONTAINER:
		imagePath = path.Join(tempDirPath, "erofs.img")

		err = s.createErofsImage(imagePath, combinedFsPath)
		if err != nil {
			return fmt.Errorf("creating erofs image: %w", err)
		}

	case northbound.ImageType_IMAGE_TYPE_MICROVM_ROOTFS:
		imagePath = path.Join(tempDirPath, "ext4.img")

		err = s.createExt4Image(ctx, imagePath, fsSize)
		if err != nil {
			return fmt.Errorf("creating image: %w", err)
		}

		// mount and copy
		mntPath := path.Join(tempDirPath, "mnt")

		err = os.Mkdir(mntPath, 0o755)
		if err != nil {
			return fmt.Errorf("creating mount directory: %w", err)
		}

		err = run("mount", "-o", "loop", imagePath, mntPath)
		if err != nil {
			return fmt.Errorf("mounting image filesystem: %w", err)
		}

		defer func() {
			err = unix.Unmount(mntPath, unix.MNT_DETACH)
			if err != nil {
				logging.Logger.Errorf("unmounting image filesystem: %v\n", err)
				return
			}

			err = os.Remove(mntPath)
			if err != nil {
				logging.Logger.Errorf("removing mount directory: %v\n", err)
				return
			}
		}()

		err = run("cp", "-a", combinedFsPath+"/.", mntPath)
		if err != nil {
			return fmt.Errorf("copying untarred layers: %w", err)
		}

	default:
		return fmt.Errorf("unreachable")
	}

	// move image to storage path
	imageType, err := mapImageTypeFromProto(req.Metadata.Type)
	if err != nil {
		return err
	}

	destPath := s.makeStoragePath(hexHash, imageType)

	err = os.MkdirAll(path.Dir(destPath), 0o700)
	if err != nil {
		return err
	}

	err = os.Rename(imagePath, destPath)
	if err != nil {
		return err
	}

	// save image in db
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	metadataBytes, err := json.Marshal(ociConfig)
	if err != nil {
		return fmt.Errorf("marshaling oci config: %w", err)
	}

	initMode, err := initModeOf(req.GetMetadata().GetInitMode())
	if err != nil {
		return err
	}

	dbContext.Images().Insert(repositories.NewImage(
		id,
		hexHash,
		imageType,
		req.Metadata.Arch,
		req.Metadata.Name,
		req.Metadata.Description,
		pointer.To(string(metadataBytes)),
		initMode,
		uint64(fsSize), //nolint:gosec // Filesystem sizes are never negative.
	))

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return err
	}

	err = resp.Send(&northbound.CreateImageFromURLResponse{
		Sha256: &hexHash,
	})
	if err != nil {
		return err
	}

	return nil
}

func (s *ImagesServiceServer) createErofsImage(imagePath string, rootDir string) error {
	err := run(
		"mkfs.erofs",
		imagePath,
		rootDir,
	)
	if err != nil {
		return fmt.Errorf("creating erofs image: %w", err)
	}

	return nil
}

func (s *ImagesServiceServer) createExt4Image(ctx context.Context, imagePath string, imageSize int64) error {
	f, err := os.OpenFile(imagePath, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o644) //nolint:gosec // The path is a constant name in a beanstack-made temp directory.
	if err != nil {
		return fmt.Errorf("opening ext4 image file: %w", err)
	}
	defer logging.CloseAndLog(ctx, f, "ext4 image file")

	err = f.Truncate(imageSize)
	if err != nil {
		return fmt.Errorf("truncating ext4 image file: %w", err)
	}

	err = f.Close()
	if err != nil {
		return fmt.Errorf("closing ext4 image file: %w", err)
	}

	err = run("mkfs.ext4", "-F", "-m", "0", imagePath)
	if err != nil {
		return fmt.Errorf("creating ext4 filesystem: %w", err)
	}

	return nil
}

func run(name string, args ...string) error {
	cmd := exec.Command(name, args...) //nolint:gosec // Callers pass constant tools and beanstack-built paths, and exec runs no shell.

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("running %s: %w", name, err)
	}

	return nil
}

func (s *ImagesServiceServer) calculateImageSize(path string) (int64, error) {
	imageSize, err := dirSize(path)
	if err != nil {
		return 0, fmt.Errorf("calculating image size: %w", err)
	}

	imageSize = imageSize * 13 / 10 // add 30% overhead

	const round = int64(256 * 1024 * 1024) // 256MiB

	imageSize = (imageSize + round - 1) / round * round // round up to the nearest 256MiB

	imageSize = max(imageSize, 2*1024*1024*1024) // use at least 2GiB

	return imageSize, nil
}

func dirSize(path string) (int64, error) {
	var size int64

	err := filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() {
			size += info.Size()
		}

		return err
	})

	return size, err
}

func (s *ImagesServiceServer) untarOciLayer(ctx context.Context, layer v1.Descriptor, tempDirPath string) error {
	layerFilePath := path.Join(tempDirPath, layer.Digest.Hex())

	layerFile, err := os.Open(layerFilePath) //nolint:gosec // The digest was validated where the manifest was parsed.
	if err != nil {
		return fmt.Errorf("opening layer file: %w", err)
	}
	defer logging.CloseAndLog(ctx, layerFile, "image layer file")

	err = archive.Untar(path.Join(tempDirPath, "tmp"), layerFile, logging.Logger)
	if err != nil {
		return fmt.Errorf("untarring layer: %w", err)
	}

	return nil
}

func (s *ImagesServiceServer) downloadOciLayer(ctx context.Context, downloadSession *download.Session, layer v1.Descriptor, tempDirPath string) error {
	layerReadCloser, err := downloadSession.FetchLayer(ctx, layer.Digest, layer.MediaType)
	if err != nil {
		return fmt.Errorf("fetching layer %q: %w", layer.Digest.Hex(), err)
	}
	defer logging.CloseAndLog(ctx, layerReadCloser, "image layer reader")

	layerPath := path.Join(tempDirPath, layer.Digest.Hex())

	layerFile, err := os.Create(layerPath) //nolint:gosec // The digest was validated where the manifest was parsed.
	if err != nil {
		return fmt.Errorf("creating layer file: %w", err)
	}
	defer logging.CloseAndLog(ctx, layerFile, "image layer file")

	_, err = io.Copy(layerFile, layerReadCloser)
	if err != nil {
		return fmt.Errorf("copying layer: %w", err)
	}

	err = layerFile.Close()
	if err != nil {
		return fmt.Errorf("closing layer file: %w", err)
	}

	return nil
}

func (s *ImagesServiceServer) ListImages(ctx context.Context, _ *connect.Request[northbound.ListImagesRequest]) (*connect.Response[northbound.ListImagesResponse], error) {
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
		initMode, err := initModeProtoOf(image.GetInitMode())
		if err != nil {
			return nil, err
		}

		imageType, err := mapImageTypeToProto(image.GetType())
		if err != nil {
			return nil, err
		}

		resp.Images = append(resp.Images, &northbound.ImageInfo{
			Type:        imageType,
			Size:        image.GetSize(),
			Name:        image.GetName(),
			Description: image.GetDescription(),
			Sha256:      image.GetSha256(),
			InitMode:    initMode,
		})
	}

	return connect.NewResponse(resp), nil
}

func (s *ImagesServiceServer) DeleteImage(ctx context.Context, req *connect.Request[northbound.DeleteImageRequest]) (*connect.Response[northbound.DeleteImageResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	image, err := dbContext.Images().First(ctx, repositories.NewImageFilter().WithIdentifier(req.Msg.GetIdentifier()))
	if err != nil {
		return nil, err
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("image_sha256", image.GetSha256()))

	dbContext.Images().Delete(image)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, err
	}

	// images are content-addressed by (sha256, type) and can be deduplicated
	// across multiple names/records, so only remove the on-disk file once no
	// other image row of the same type still references it
	stillReferenced, err := dbContext.Images().Any(ctx, repositories.NewImageFilter().WithSha256(image.GetSha256()).WithType(image.GetType()))
	if err != nil {
		return nil, fmt.Errorf("checking for other images sharing this file: %w", err)
	}

	if !stillReferenced {
		err = os.Remove(s.makeStoragePath(image.GetSha256(), image.GetType()))
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}

	return connect.NewResponse(&northbound.DeleteImageResponse{}), nil
}

type HashAndProgressReporter struct {
	reader          io.Reader
	hasher          hash.Hash
	progressCb      func(int64) error
	currentProgress int64
}

func NewHashAndProgressReporter(
	reader io.Reader,
	progressCb func(progress int64) error,
) *HashAndProgressReporter {
	return &HashAndProgressReporter{
		reader:     reader,
		progressCb: progressCb,
		hasher:     sha256.New(),
	}
}

func (h *HashAndProgressReporter) Read(p []byte) (int, error) {
	n, err := h.reader.Read(p)

	if n > 0 {
		h.hasher.Write(p[:n])
		h.currentProgress += int64(n)

		cbErr := h.progressCb(h.currentProgress)
		if cbErr != nil && err == nil {
			err = fmt.Errorf("reporting progress: %w", cbErr)
		}
	}

	return n, err
}

func (h *HashAndProgressReporter) Hash() []byte {
	return h.hasher.Sum(nil)
}
