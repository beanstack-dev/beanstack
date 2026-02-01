package images

import (
	"beanstack/internal/imagemanager/config"
	"context"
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
}

func (qm *qcow2Manager) EnsureExists(ctx context.Context, ref *Qcow2Ref) (*Qcow2Artifact, error) {
	panic("implement me")
}
