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

type Qcow2Ref struct {
	Source Source
}

type Qcow2Artifact struct {
	Path string
}

type Qcow2Manager interface {
	EnsureExists(ctx context.Context, ref *Qcow2Ref) (*Qcow2Artifact, error)
}

var Qcow2ManagerInstance Qcow2Manager

func InitQcow2(c config.Config) {
	Qcow2ManagerInstance = &qcow2Manager{
		storageDirectory: c.Qcow2StorageDirectory,
	}
}

type qcow2Manager struct {
	storageDirectory string
	sf               singleflight.Group
}

func (qm *qcow2Manager) EnsureExists(ctx context.Context, ref *Qcow2Ref) (*Qcow2Artifact, error) {
	ctx = context.WithoutCancel(ctx)
	artifactDirectory := path.Join(qm.storageDirectory, ref.Source.GetSourceType(), ref.Source.GetRefHash())

	res, err, _ := qm.sf.Do(artifactDirectory, func() (any, error) {
		result := &Qcow2Artifact{
			Path: path.Join(artifactDirectory, "disk.qcow2"),
		}

		isCompleted, err := IsCompleted(artifactDirectory)
		if err != nil {
			return nil, fmt.Errorf("checking if qcow2 exists: %w", err)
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
			err = qm.materializeLocal(src, artifactDirectory)
			if err != nil {
				return nil, fmt.Errorf("materializing local source: %w", err)
			}

		case *RemoteSource:
			err = qm.materializeRemote(ctx, src, artifactDirectory)
			if err != nil {
				return nil, fmt.Errorf("materializing remote source: %w", err)
			}

		default:
			return nil, fmt.Errorf("unknown source type: %T", ref.Source)
		}

		err = MarkCompleted(artifactDirectory, ref.Source)
		if err != nil {
			return nil, fmt.Errorf("marking artifact as completed: %w", err)
		}

		return result, nil
	})
	if err != nil {
		return nil, fmt.Errorf("ensuring qcow2 exists: %w", err)
	}

	return res.(*Qcow2Artifact), nil
}

func (qm *qcow2Manager) materializeLocal(src *LocalSource, artifactDirectory string) error {
	err := files.Copy(src.path, path.Join(artifactDirectory, "disk.qcow2"))
	if err != nil {
		return fmt.Errorf("copying local source: %w", err)
	}

	return nil
}

func (qm *qcow2Manager) materializeRemote(
	ctx context.Context,
	src *RemoteSource,
	artifactDirectory string,
) error {
	err := downloadSingleFile(ctx, src, artifactDirectory, "disk.qcow2")
	if err != nil {
		return fmt.Errorf("downloading qcow2: %w", err)
	}

	return nil
}
