package db

import (
	"beanstack/internal/controlplane/repositories"
	"context"
)

type Context interface {
	Nodes() repositories.NodeRepository
	Instances() repositories.InstanceRepository
	Volumes() repositories.VolumeRepository

	SaveChanges(ctx context.Context) error
}
