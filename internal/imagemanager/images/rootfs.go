package images

import (
	"beanstack/internal/imagemanager/config"
	"context"
)

type RootFsRef struct {
	Source Source
}

type RootFsArtifact struct {
	Path string
}

type RootFsManager interface {
	EnsureExists(ctx context.Context, ref *RootFsRef) (*RootFsArtifact, error)
}

var RootFsManagerInstance RootFsManager

func InitRootFs(c config.Config) {
	RootFsManagerInstance = &rootFsManager{
		storageDirectory: c.RootFsStorageDirectory,
	}
}

type rootFsManager struct {
	storageDirectory string
}

func (rm *rootFsManager) EnsureExists(ctx context.Context, ref *RootFsRef) (*RootFsArtifact, error) {
	panic("implement me")
}
