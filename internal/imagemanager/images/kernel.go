package images

import (
	"beanstack/internal/imagemanager/config"
	"beanstack/internal/utils/files"
	"context"
	"fmt"
	"os"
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

func InitKernel(c config.Config) {
	KernelManagerInstance = &kernelManager{
		storageDirectory: c.KernelStorageDirectory,
	}
}

type kernelManager struct {
	storageDirectory string
	sf               singleflight.Group
}

func (km *kernelManager) EnsureExists(ctx context.Context, ref *KernelRef) (*KernelArtifact, error) {
	ctx = context.WithoutCancel(ctx)
	artifactDirectory := path.Join(km.storageDirectory, ref.Source.GetSourceType(), ref.Source.GetRefHash())

	res, err, _ := km.sf.Do(artifactDirectory, func() (any, error) {
		result := &KernelArtifact{
			Path: path.Join(artifactDirectory, "kernel"),
		}

		isCompleted, err := IsCompleted(artifactDirectory)
		if err != nil {
			return nil, fmt.Errorf("checking if kernel exists: %w", err)
		}
		if isCompleted {
			return result, nil
		}

		_ = os.RemoveAll(artifactDirectory)
		err = os.MkdirAll(artifactDirectory, 0755)
		if err != nil {
			return nil, fmt.Errorf("creating artifact directory: %w", err)
		}

		switch src := ref.Source.(type) {
		case *LocalSource:
			err = km.materializeLocal(src, artifactDirectory)
			if err != nil {
				return nil, fmt.Errorf("materializing local source: %w", err)
			}

		case *RemoteSource:
			err = km.materializeRemote(ctx, src, artifactDirectory)
			if err != nil {
				return nil, fmt.Errorf("materializing remote source: %w", err)
			}

		default:
			return nil, fmt.Errorf("unimplemented source type: %T", ref.Source)
		}

		err = MarkCompleted(artifactDirectory, ref.Source)
		if err != nil {
			return nil, fmt.Errorf("marking artifact as completed: %w", err)
		}

		return result, nil
	})
	if err != nil {
		return nil, fmt.Errorf("ensuring kernel exists: %w", err)
	}

	return res.(*KernelArtifact), nil
}

func (km *kernelManager) materializeLocal(src *LocalSource, artifactDirectory string) error {
	err := files.Copy(src.path, path.Join(artifactDirectory, "kernel"))
	if err != nil {
		return fmt.Errorf("copying local source: %w", err)
	}

	return nil
}

func (km *kernelManager) materializeRemote(
	ctx context.Context,
	src *RemoteSource,
	artifactDirectory string,
) error {
	err := downloadSingleFile(ctx, src, artifactDirectory, "kernel")
	if err != nil {
		return fmt.Errorf("downloading kernel: %w", err)
	}

	return nil
}
