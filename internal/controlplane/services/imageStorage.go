package services

import (
	"beanstack/internal/controlplane/repositories"
	"fmt"
	"os"
	"path"

	"github.com/google/uuid"
)

type ImageStorage struct {
	root     string
	tempRoot string
}

func NewImageStorage(root string, tempRoot string) ImageStorage {
	return ImageStorage{root: root, tempRoot: tempRoot}
}

func (s ImageStorage) EnsureDirectories() error {
	err := os.MkdirAll(s.tempRoot, 0o700)
	if err != nil {
		return fmt.Errorf("ensuring temp directory: %w", err)
	}

	err = os.MkdirAll(s.root, 0o700)
	if err != nil {
		return fmt.Errorf("ensuring storage directory: %w", err)
	}

	return nil
}

func (s ImageStorage) Path(sha256 string, imageType repositories.ImageType) string {
	first := sha256[0:2]
	second := sha256[2:4]

	return path.Join(s.root, imageStorageFormatDir(imageType), first, second, sha256)
}

func (s ImageStorage) TempPath(id uuid.UUID) string {
	return path.Join(s.tempRoot, id.String())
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
