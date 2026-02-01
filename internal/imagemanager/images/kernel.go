package images

import (
	"beanstack/internal/imagemanager/config"
	"beanstack/internal/utils/files"
	"context"
	"fmt"
	"path"
	"sync"
)

type KernelRef struct {
	Source Source
}

type KernelArtifact struct {
	Path string
}

type KernelManager interface {
	EnsureExists(context.Context, *KernelRef) (*KernelArtifact, error)
}

var KernelManagerInstance KernelManager

func InitKernel(c config.Config) KernelManager {
	return &kernelManager{
		storageDirectory: c.KernelStorageDirectory,
	}
}

type kernelManager struct {
	storageDirectory string

	mu sync.Mutex
}

func (km *kernelManager) EnsureExists(ctx context.Context, ref *KernelRef) (*KernelArtifact, error) {
	km.mu.Lock()
	defer km.mu.Unlock()

	artifactPath := path.Join(km.storageDirectory, ref.Source.GetSourceType(), ref.Source.GetRefHash())
	exists, err := files.Exists(artifactPath)
	if err != nil {
		return nil, err
	}
	if exists {
		return &KernelArtifact{
			Path: artifactPath,
		}, nil
	}

	switch ref.Source.(type) {
	case *LocalSource:
		panic("not implemented")
	case *RemoteSource:
		panic("not implemented")
	default:
		return nil, fmt.Errorf("unimplemented source type: %T", ref.Source)
	}
}
