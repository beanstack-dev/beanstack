package db

import (
	"beanstack/internal/agent/repositories"
	"context"
)

const (
	ClusterType = iota
	VmType
	NetworkType
	NetworkAdapterType
	VolumeType
	ContainerType
	MicroVmType
)

type Context interface {
	Cluster() repositories.ClusterRepository
	Vms() repositories.VmRepository
	Networks() repositories.NetworkRepository
	NetworkAdapters() repositories.NetworkAdapterRepository
	Volumes() repositories.VolumeRepository
	Containers() repositories.ContainerRepository
	MicroVms() repositories.MicroVmRepository

	SaveChanges(ctx context.Context) error
}
