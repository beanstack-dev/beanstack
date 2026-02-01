package images

import (
	"beanstack/internal/imagemanager/config"
	"beanstack/internal/utils/files"
	"context"
	"fmt"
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
	artifactPath := path.Join(qm.storageDirectory, ref.Source.GetSourceType(), ref.Source.GetRefHash())

	res, err, _ := qm.sf.Do(artifactPath, func() (any, error) {
		exists, err := files.Exists(artifactPath)
		if err != nil {
			return nil, fmt.Errorf("failed to check if qcow2 exists: %w", err)
		}
		if exists {
			return &Qcow2Artifact{
				Path: artifactPath,
			}, nil
		}

		switch ref.Source.(type) {
		case *LocalSource:
			panic("not implemented")
		case *RemoteSource:
			panic("not implemented")
		default:
			return nil, fmt.Errorf("unknown source type: %T", ref.Source)
		}
	})

	return res.(*Qcow2Artifact), err
}
