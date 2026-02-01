package images

import (
	"beanstack/internal/imagemanager/config"
	"beanstack/internal/utils/files"
	"context"
	"errors"
	"os"
	"path"
	"sync"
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

	mu sync.Mutex
}

func (om *ociManager) EnsureExists(ctx context.Context, image *OciImageRef) (*OciArtifact, error) {
	om.mu.Lock()
	defer om.mu.Unlock()

	artifactPath := path.Join(om.storageDirectory, image.Source.GetSourceType(), image.Source.GetRefHash())
	exists, err := files.Exists(artifactPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if exists {
		return &OciArtifact{
			Path: artifactPath,
		}, nil
	}

	return nil, nil
}
