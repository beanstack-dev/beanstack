package db

import (
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"
)

type SaveChangesError struct {
	Msg string
	Sql string
}

func (e SaveChangesError) Error() string {
	return fmt.Sprintf("%s in %q", e.Msg, e.Sql)
}

type Context interface {
	Nodes() repositories.NodeRepository
	Instances() repositories.InstanceRepository
	Volumes() repositories.VolumeRepository
	Pools() repositories.PoolRepository
	Networks() repositories.NetworkRepository
	Vnis() repositories.VniRepository
	NetworkAdapters() repositories.NetworkAdapterRepository
	IpAddresses() repositories.IpAddressRepository
	InstanceReconciliationStates() repositories.InstanceReconciliationStateRepository
	JoinedNodes() repositories.JoinedNodeRepository
	Images() repositories.ImageRepository

	SaveChanges(ctx context.Context) error
}
