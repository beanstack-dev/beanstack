package commands

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/volumeservice/models"
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/google/uuid"
)

type CreateVolumeCommand struct {
	VolumeID  uuid.UUID
	PoolID    uuid.UUID
	SizeBytes uint64
	Content   models.VolumeContent
}

type CreateVolumeResult struct {
	Path string
}

type CreateVolumeHandler struct {
	volumeStorageDirectory string
}

func NewCreateVolumeHandler(volumeStorageDirectory string) *CreateVolumeHandler {
	return &CreateVolumeHandler{
		volumeStorageDirectory: volumeStorageDirectory,
	}
}

func (h *CreateVolumeHandler) Handle(ctx context.Context, command CreateVolumeCommand) (CreateVolumeResult, error) {
	path := models.VolumePath(h.volumeStorageDirectory, command.PoolID, command.VolumeID)

	err := os.MkdirAll(filepath.Dir(path), 0o750)
	if err != nil {
		return CreateVolumeResult{}, fmt.Errorf("creating pool directory: %w", err)
	}

	switch command.Content {
	case models.VolumeContentBlock:
		err = createBlockVolume(ctx, path, command.SizeBytes)

	case models.VolumeContentFilesystem:
		err = createFilesystemVolume(path)

	default:
		return CreateVolumeResult{}, fmt.Errorf("unknown volume content: %s", command.Content)
	}

	if err != nil {
		return CreateVolumeResult{}, err
	}

	return CreateVolumeResult{Path: path}, nil
}

func createBlockVolume(ctx context.Context, path string, sizeBytes uint64) error {
	stat, err := os.Stat(path)
	if err == nil {
		if stat.IsDir() {
			return fmt.Errorf("volume path %q already exists as a directory", path)
		}

		if stat.Size() != int64(sizeBytes) { //nolint:gosec // The control plane refuses sizes above MaxInt64.
			return fmt.Errorf("volume file %q already exists with size %d, requested %d", path, stat.Size(), sizeBytes)
		}

		return nil
	}

	if !os.IsNotExist(err) {
		return fmt.Errorf("checking volume path: %w", err)
	}

	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640) //nolint:gosec // The path is the pool directory and two parsed uuids.
	if err != nil {
		return fmt.Errorf("creating volume file: %w", err)
	}
	defer logging.CloseAndLog(ctx, file, "volume file")

	err = file.Truncate(int64(sizeBytes)) //nolint:gosec // The control plane refuses sizes above MaxInt64.
	if err != nil {
		return fmt.Errorf("sizing volume file: %w", err)
	}

	err = file.Close()
	if err != nil {
		return fmt.Errorf("closing volume file: %w", err)
	}

	return nil
}

func createFilesystemVolume(path string) error {
	stat, err := os.Stat(path)
	if err == nil {
		if !stat.IsDir() {
			return fmt.Errorf("volume path %q already exists as a file", path)
		}

		return nil
	}

	if !os.IsNotExist(err) {
		return fmt.Errorf("checking volume path: %w", err)
	}

	err = os.Mkdir(path, 0o750)
	if err != nil {
		return fmt.Errorf("creating volume directory: %w", err)
	}

	return nil
}
