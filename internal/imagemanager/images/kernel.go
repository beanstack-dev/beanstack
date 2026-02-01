package images

import (
	"beanstack/internal/imagemanager/config"
	"context"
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
}

func (km *kernelManager) EnsureExists(ctx context.Context, ref *KernelRef) (*KernelArtifact, error) {
	panic("implement me")
}
