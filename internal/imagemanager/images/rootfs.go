package images

import (
	"beanstack/internal/imagemanager/config"
	"beanstack/internal/utils/files"
	"context"
	"fmt"
	"path"
	"sync"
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

	mu sync.Mutex
}

func (rm *rootFsManager) EnsureExists(ctx context.Context, ref *RootFsRef) (*RootFsArtifact, error) {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	artifactPath := path.Join(rm.storageDirectory, ref.Source.GetSourceType(), ref.Source.GetRefHash())
	exists, err := files.Exists(artifactPath)
	if err != nil {
		return nil, fmt.Errorf("failed to check if rootfs exists: %w", err)
	}
	if exists {
		return &RootFsArtifact{
			Path: artifactPath,
		}, nil
	}

	switch ref.Source.(type) {
	case *LocalSource:
		panic("not implemented")
	case *RemoteSource:
		panic("not implemented")
	case *OciSource:
		panic("not implemented")
	default:
		return nil, fmt.Errorf("unimplemented source type: %T", ref.Source)
	}
}
