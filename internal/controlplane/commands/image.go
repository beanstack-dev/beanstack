package commands

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/pointer"
	"beanstack/oci/archive"
	"beanstack/oci/download"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"golang.org/x/sys/unix"
)

type ImageMetadata struct {
	Type        models.ImageType
	Arch        string
	Size        *uint64
	Name        *string
	Description *string
	Sha256      *string
	InitMode    models.InitMode
}

type ImageProgress func(done uint64, total *uint64) error

type CreateImageFromUploadCommand struct {
	Metadata ImageMetadata
	Data     io.Reader
	Progress ImageProgress
}

type CreateImageFromUploadResult struct {
	Sha256 string
	Size   uint64
}

type CreateImageFromUploadHandler struct {
	dbFactory    db.Factory
	imageStorage services.ImageStorage
}

func NewCreateImageFromUploadHandler(dbFactory db.Factory, imageStorage services.ImageStorage) *CreateImageFromUploadHandler {
	return &CreateImageFromUploadHandler{
		dbFactory:    dbFactory,
		imageStorage: imageStorage,
	}
}

func (h *CreateImageFromUploadHandler) Handle(ctx context.Context, command CreateImageFromUploadCommand) (CreateImageFromUploadResult, error) {
	err := h.imageStorage.EnsureDirectories()
	if err != nil {
		return CreateImageFromUploadResult{}, err
	}

	hexHash, size, err := storeImageData(ctx, h.dbFactory, h.imageStorage, command.Metadata, command.Metadata.Size, command.Data, command.Progress)
	if err != nil {
		return CreateImageFromUploadResult{}, err
	}

	return CreateImageFromUploadResult{Sha256: hexHash, Size: size}, nil
}

type CreateImageFromURLCommand struct {
	Source   string
	Metadata ImageMetadata
	Progress ImageProgress
}

type CreateImageFromURLResult struct {
	Sha256 string
}

type CreateImageFromURLHandler struct {
	dbFactory    db.Factory
	imageStorage services.ImageStorage
}

func NewCreateImageFromURLHandler(dbFactory db.Factory, imageStorage services.ImageStorage) *CreateImageFromURLHandler {
	return &CreateImageFromURLHandler{
		dbFactory:    dbFactory,
		imageStorage: imageStorage,
	}
}

func (h *CreateImageFromURLHandler) Handle(ctx context.Context, command CreateImageFromURLCommand) (CreateImageFromURLResult, error) {
	err := h.imageStorage.EnsureDirectories()
	if err != nil {
		return CreateImageFromURLResult{}, err
	}

	var hexHash string

	switch {
	case strings.HasPrefix(command.Source, "oci://"):
		hexHash, err = h.createImageFromOciURL(ctx, command)
	default:
		hexHash, err = h.createImageFromHTTPURL(ctx, command)
	}

	if err != nil {
		return CreateImageFromURLResult{}, err
	}

	return CreateImageFromURLResult{Sha256: hexHash}, nil
}

func (h *CreateImageFromURLHandler) createImageFromHTTPURL(ctx context.Context, command CreateImageFromURLCommand) (string, error) {
	size := command.Metadata.Size

	res, err := http.Get(command.Source)
	if err != nil {
		return "", fmt.Errorf("%w: %w", models.ErrImageSourceUnavailable, err)
	}

	defer logging.CloseAndLog(ctx, res.Body, "image download response body")

	if res.StatusCode != 200 {
		return "", fmt.Errorf("status code %d: %w", res.StatusCode, models.ErrImageSourceUnavailable)
	}

	if res.ContentLength != -1 {
		if size == nil {
			size = pointer.To(uint64(res.ContentLength)) //nolint:gosec // ContentLength is -1 or a non-negative size, and -1 is excluded above.
		} else if *size != uint64(res.ContentLength) { //nolint:gosec // ContentLength is -1 or a non-negative size, and -1 is excluded above.
			return "", fmt.Errorf("declared %d, got %d: %w", *size, res.ContentLength, models.ErrImageSizeMismatch)
		}
	}

	hexHash, _, err := storeImageData(ctx, h.dbFactory, h.imageStorage, command.Metadata, size, res.Body, command.Progress)
	if err != nil {
		return "", err
	}

	return hexHash, nil
}

func storeImageData(
	ctx context.Context,
	dbFactory db.Factory,
	imageStorage services.ImageStorage,
	metadata ImageMetadata,
	size *uint64,
	data io.Reader,
	progress ImageProgress,
) (string, uint64, error) {
	id := uuid.New()
	tempPath := imageStorage.TempPath(id)

	f, err := os.OpenFile(tempPath, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // The path is the temp directory and an image uuid.
	if err != nil {
		return "", 0, err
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

	var currentBytes uint64

	reader := newHashingReader(data, func(read uint64) error {
		currentBytes = read

		return progress(currentBytes, size)
	})

	_, err = io.Copy(f, reader)
	if err != nil {
		return "", 0, err
	}

	err = f.Close()
	closed = true

	if err != nil {
		return "", 0, fmt.Errorf("closing temp file: %w", err)
	}

	if size != nil {
		if *size != currentBytes {
			return "", 0, fmt.Errorf("declared %d, got %d: %w", *size, currentBytes, models.ErrImageSizeMismatch)
		}
	} else {
		size = pointer.To(currentBytes)
	}

	computedHash := reader.Hash()

	if metadata.Sha256 != nil {
		expectedHash, err := hex.DecodeString(*metadata.Sha256)
		if err != nil {
			return "", 0, err
		}

		if !bytes.Equal(expectedHash, computedHash) {
			return "", 0, fmt.Errorf("computed %q, declared %q: %w", computedHash, expectedHash, models.ErrImageHashMismatch)
		}
	}

	hexHash := hex.EncodeToString(computedHash)

	destPath := imageStorage.Path(hexHash, metadata.Type)

	err = os.MkdirAll(path.Dir(destPath), 0o700)
	if err != nil {
		return "", 0, err
	}

	err = os.Rename(tempPath, destPath)
	if err != nil {
		return "", 0, err
	}

	moved = true

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return "", 0, fmt.Errorf("creating db context: %w", err)
	}

	dbContext.Images().Insert(models.NewImage(
		id,
		hexHash,
		metadata.Type,
		metadata.Arch,
		metadata.Name,
		metadata.Description,
		nil,
		metadata.InitMode,
		*size,
	))

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return "", 0, err
	}

	return hexHash, *size, nil
}

func (h *CreateImageFromURLHandler) createImageFromOciURL(ctx context.Context, command CreateImageFromURLCommand) (string, error) {
	switch command.Metadata.Type {
	case models.ImageTypeContainerImage, models.ImageTypeMicroVMRootFs:
		break
	default:
		return "", fmt.Errorf("image type %s: %w", command.Metadata.Type, models.ErrImageTypeNotFromOci)
	}

	ref, err := download.ParseImageRef(command.Source)
	if err != nil {
		return "", fmt.Errorf("%w: %w", models.ErrImageSourceInvalid, err)
	}

	id := uuid.New()
	tempDirPath := h.imageStorage.TempPath(id)

	err = os.MkdirAll(tempDirPath, 0o700)
	if err != nil {
		return "", err
	}

	defer func() {
		err = os.RemoveAll(tempDirPath)
		if err != nil {
			logging.Logger.Errorf("removing temp dir: %v\n", err)
			return
		}
	}()

	downloadSession, err := download.NewSession(ctx, ref, logging.FromContext(ctx))
	if err != nil {
		return "", fmt.Errorf("creating download session: %w: %w", models.ErrImageSourceUnavailable, err)
	}

	manifest, computedHash, err := downloadSession.FetchManifest(ctx)
	if err != nil {
		return "", fmt.Errorf("fetching manifest: %w: %w", models.ErrImageSourceUnavailable, err)
	}

	hexHash := hex.EncodeToString(computedHash)

	ociConfig, err := downloadSession.FetchConfig(ctx, manifest.Config.Digest)
	if err != nil {
		return "", fmt.Errorf("fetching config: %w", err)
	}

	for _, layer := range manifest.Layers {
		err = downloadOciLayer(ctx, downloadSession, layer, tempDirPath)
		if err != nil {
			return "", fmt.Errorf("materializing layer: %w", err)
		}
	}

	combinedFsPath := path.Join(tempDirPath, "tmp")

	err = os.Mkdir(combinedFsPath, 0o755)
	if err != nil {
		return "", fmt.Errorf("creating tmp untar directory: %w", err)
	}

	for _, layer := range manifest.Layers {
		err = untarOciLayer(ctx, layer, tempDirPath)
		if err != nil {
			return "", fmt.Errorf("untaring layer: %w", err)
		}
	}

	fsSize, err := calculateImageSize(combinedFsPath)
	if err != nil {
		return "", fmt.Errorf("calculating fs size: %w", err)
	}

	var imagePath string

	switch command.Metadata.Type {
	case models.ImageTypeContainerImage:
		imagePath = path.Join(tempDirPath, "erofs.img")

		err = createErofsImage(imagePath, combinedFsPath)
		if err != nil {
			return "", fmt.Errorf("creating erofs image: %w", err)
		}

	case models.ImageTypeMicroVMRootFs:
		imagePath = path.Join(tempDirPath, "ext4.img")

		err = createExt4Image(ctx, imagePath, fsSize)
		if err != nil {
			return "", fmt.Errorf("creating image: %w", err)
		}

		mntPath := path.Join(tempDirPath, "mnt")

		err = os.Mkdir(mntPath, 0o755)
		if err != nil {
			return "", fmt.Errorf("creating mount directory: %w", err)
		}

		err = run("mount", "-o", "loop", imagePath, mntPath)
		if err != nil {
			return "", fmt.Errorf("mounting image filesystem: %w", err)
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
			return "", fmt.Errorf("copying untarred layers: %w", err)
		}

	default:
		return "", fmt.Errorf("unreachable")
	}

	destPath := h.imageStorage.Path(hexHash, command.Metadata.Type)

	err = os.MkdirAll(path.Dir(destPath), 0o700)
	if err != nil {
		return "", err
	}

	err = os.Rename(imagePath, destPath)
	if err != nil {
		return "", err
	}

	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return "", fmt.Errorf("creating db context: %w", err)
	}

	metadataBytes, err := json.Marshal(ociConfig)
	if err != nil {
		return "", fmt.Errorf("marshaling oci config: %w", err)
	}

	dbContext.Images().Insert(models.NewImage(
		id,
		hexHash,
		command.Metadata.Type,
		command.Metadata.Arch,
		command.Metadata.Name,
		command.Metadata.Description,
		pointer.To(string(metadataBytes)),
		command.Metadata.InitMode,
		uint64(fsSize), //nolint:gosec // Filesystem sizes are never negative.
	))

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return "", err
	}

	return hexHash, nil
}

func createErofsImage(imagePath string, rootDir string) error {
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

func createExt4Image(ctx context.Context, imagePath string, imageSize int64) error {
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

func calculateImageSize(path string) (int64, error) {
	imageSize, err := dirSize(path)
	if err != nil {
		return 0, fmt.Errorf("calculating image size: %w", err)
	}

	imageSize = imageSize * 13 / 10

	const round = int64(256 * 1024 * 1024)

	imageSize = (imageSize + round - 1) / round * round

	imageSize = max(imageSize, 2*1024*1024*1024)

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

func untarOciLayer(ctx context.Context, layer v1.Descriptor, tempDirPath string) error {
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

func downloadOciLayer(ctx context.Context, downloadSession *download.Session, layer v1.Descriptor, tempDirPath string) error {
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

type hashingReader struct {
	reader   io.Reader
	hasher   hash.Hash
	progress func(read uint64) error
	read     uint64
}

func newHashingReader(reader io.Reader, progress func(read uint64) error) *hashingReader {
	return &hashingReader{
		reader:   reader,
		hasher:   sha256.New(),
		progress: progress,
	}
}

func (h *hashingReader) Read(p []byte) (int, error) {
	n, err := h.reader.Read(p)

	if n > 0 {
		h.hasher.Write(p[:n])
		h.read += uint64(n) //nolint:gosec // Read counts are never negative.

		progressErr := h.progress(h.read)
		if progressErr != nil && err == nil {
			err = fmt.Errorf("reporting progress: %w", progressErr)
		}
	}

	return n, err
}

func (h *hashingReader) Hash() []byte {
	return h.hasher.Sum(nil)
}

type DeleteImageCommand struct {
	Identifier string
}

type DeleteImageResult struct{}

type DeleteImageHandler struct {
	dbFactory    db.Factory
	imageStorage services.ImageStorage
}

func NewDeleteImageHandler(dbFactory db.Factory, imageStorage services.ImageStorage) *DeleteImageHandler {
	return &DeleteImageHandler{
		dbFactory:    dbFactory,
		imageStorage: imageStorage,
	}
}

func (h *DeleteImageHandler) Handle(ctx context.Context, command DeleteImageCommand) (DeleteImageResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return DeleteImageResult{}, fmt.Errorf("creating db context: %w", err)
	}

	image, err := dbContext.Images().First(ctx, repositories.NewImageFilter().WithIdentifier(command.Identifier))
	if err != nil {
		return DeleteImageResult{}, err
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("image_sha256", image.GetSha256()))

	dbContext.Images().Delete(image)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return DeleteImageResult{}, err
	}

	stillReferenced, err := dbContext.Images().Any(ctx, repositories.NewImageFilter().WithSha256(image.GetSha256()).WithType(image.GetType()))
	if err != nil {
		return DeleteImageResult{}, fmt.Errorf("checking for other images sharing this file: %w", err)
	}

	if stillReferenced {
		return DeleteImageResult{}, nil
	}

	err = os.Remove(h.imageStorage.Path(image.GetSha256(), image.GetType()))
	if err != nil && !os.IsNotExist(err) {
		return DeleteImageResult{}, err
	}

	return DeleteImageResult{}, nil
}
