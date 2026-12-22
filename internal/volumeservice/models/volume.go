package models

import (
	"path/filepath"

	"github.com/google/uuid"
)

type VolumeContent string

const (
	VolumeContentBlock      VolumeContent = "block"
	VolumeContentFilesystem VolumeContent = "filesystem"
)

func VolumePath(volumeStorageDirectory string, poolID uuid.UUID, volumeID uuid.UUID) string {
	return filepath.Join(volumeStorageDirectory, poolID.String(), volumeID.String())
}
