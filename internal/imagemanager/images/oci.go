package images

import (
	"beanstack/internal/imagemanager/config"
	"context"
)

type OciImageRef struct {
	Source Source
}

type OciArtifact struct {
	Path string
}

type OciManager interface {
	EnsureExists(context.Context, *OciImageRef) (*OciArtifact, error)
}

var OciManagerInstance OciManager

func InitOci(c config.Config) {
	OciManagerInstance = &ociManager{
		storageDirectory: c.OciStorageDirectory,
	}
}

type ociManager struct {
	storageDirectory string
}

func (m *ociManager) EnsureExists(ctx context.Context, image *OciImageRef) (*OciArtifact, error) {
	panic("implement me")
}
