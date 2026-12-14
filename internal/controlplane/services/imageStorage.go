package services

import (
	"beanstack/internal/controlplane/repositories"
	"fmt"
	"path"
)

type ImageStorage struct {
	root string
}

func NewImageStorage(root string) ImageStorage {
	return ImageStorage{root: root}
}

func (s ImageStorage) Path(sha256 string, imageType repositories.ImageType) string {
	first := sha256[0:2]
	second := sha256[2:4]

	return path.Join(s.root, imageStorageFormatDir(imageType), first, second, sha256)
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
