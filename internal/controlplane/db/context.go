package db

import (
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"
	"strings"
)

type SaveChangesError struct {
	Msg string
	Sql string
}

func (e SaveChangesError) Error() string {
	return fmt.Sprintf("%s in %q", e.Msg, e.Sql)
}

const uniqueConstraintPrefix = "UNIQUE constraint failed: "

func (e SaveChangesError) UniqueConstraint() (string, bool) {
	index := strings.Index(e.Msg, uniqueConstraintPrefix)
	if index < 0 {
		return "", false
	}

	return strings.TrimSpace(e.Msg[index+len(uniqueConstraintPrefix):]), true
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
