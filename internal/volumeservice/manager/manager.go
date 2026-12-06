package manager

import (
	"beanstack/internal/shared/logging"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/google/uuid"
)

type VolumeContent string

const (
	VolumeContentBlock      VolumeContent = "block"
	VolumeContentFilesystem VolumeContent = "filesystem"
)

type Manager interface {
	CreateVolume(ctx context.Context, poolID uuid.UUID, volumeID uuid.UUID, sizeBytes uint64, content VolumeContent) (string, error)
	DeleteVolume(poolID uuid.UUID, volumeID uuid.UUID) error
	GetVolume(poolID uuid.UUID, volumeID uuid.UUID) (string, error)
}

var ErrVolumeNotFound = errors.New("volume not found")

type manager struct {
	volumeStorageDirectory string
}

func New(volumeStorageDirectory string) Manager {
	return &manager{
		volumeStorageDirectory: volumeStorageDirectory,
	}
}

func (m *manager) volumePath(poolID uuid.UUID, volumeID uuid.UUID) string {
	return filepath.Join(m.volumeStorageDirectory, poolID.String(), volumeID.String())
}

func (m *manager) CreateVolume(ctx context.Context, poolID uuid.UUID, volumeID uuid.UUID, sizeBytes uint64, content VolumeContent) (string, error) {
	path := m.volumePath(poolID, volumeID)

	err := os.MkdirAll(filepath.Dir(path), 0o750)
	if err != nil {
		return "", fmt.Errorf("creating pool directory: %w", err)
	}

	switch content {
	case VolumeContentBlock:
		err = m.createBlockVolume(ctx, path, sizeBytes)

	case VolumeContentFilesystem:
		err = m.createFilesystemVolume(path)

	default:
		return "", fmt.Errorf("unknown volume content: %s", content)
	}

	if err != nil {
		return "", err
	}

	return path, nil
}

func (m *manager) createBlockVolume(ctx context.Context, path string, sizeBytes uint64) error {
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

func (m *manager) createFilesystemVolume(path string) error {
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

func (m *manager) GetVolume(poolID uuid.UUID, volumeID uuid.UUID) (string, error) {
	path := m.volumePath(poolID, volumeID)

	_, err := os.Stat(path)
	if os.IsNotExist(err) {
		return "", fmt.Errorf("%w: %s", ErrVolumeNotFound, volumeID)
	}

	if err != nil {
		return "", fmt.Errorf("checking volume path: %w", err)
	}

	return path, nil
}

func (m *manager) DeleteVolume(poolID uuid.UUID, volumeID uuid.UUID) error {
	path := m.volumePath(poolID, volumeID)

	err := os.RemoveAll(path)
	if err != nil {
		return fmt.Errorf("removing volume path: %w", err)
	}

	return nil
}
