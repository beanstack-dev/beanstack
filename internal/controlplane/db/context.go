package db

import (
	"beanstack/internal/controlplane/repositories"
	"context"
)

type Context interface {
	Nodes() repositories.NodeRepository
	Instances() repositories.InstanceRepository
	Volumes() repositories.VolumeRepository
	Networks() repositories.NetworkRepository
	Vnis() repositories.VniRepository
	NetworkAdapters() repositories.NetworkAdapterRepository
	InstanceReconciliationStates() repositories.InstanceReconciliationStateRepository

	SaveChanges(ctx context.Context) error
}
