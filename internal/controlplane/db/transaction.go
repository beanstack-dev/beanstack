package db

import (
	"beanstack/internal/controlplane/repositories"
	"context"
)

type Transaction interface {
	Nodes() repositories.NodeRepository
	Instances() repositories.InstanceRepository
	Volumes() repositories.VolumeRepository

	Commit(context.Context) error
	Rollback() error
}
