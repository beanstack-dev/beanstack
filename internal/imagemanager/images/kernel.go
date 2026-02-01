package images

import (
	"beanstack/internal/imagemanager/config"
	"beanstack/internal/utils/files"
	"context"
	"fmt"
	"path"

	"golang.org/x/sync/singleflight"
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
	sf               singleflight.Group
}

func (km *kernelManager) EnsureExists(ctx context.Context, ref *KernelRef) (*KernelArtifact, error) {
	artifactPath := path.Join(km.storageDirectory, ref.Source.GetSourceType(), ref.Source.GetRefHash())

	res, err, _ := km.sf.Do(artifactPath, func() (any, error) {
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
	})

	return res.(*KernelArtifact), err
}
