package db

import (
	"beanstack/internal/agent/repositories"
	"context"
)

const (
	VmType = iota
	NetworkType
	NetworkAdapterType
	VolumeType
	ContainerType
	MicroVmType
	ContainerUidRangeType
)

type Context interface {
	Vms() repositories.VmRepository
	Networks() repositories.NetworkRepository
	NetworkAdapters() repositories.NetworkAdapterRepository
	Volumes() repositories.VolumeRepository
	Containers() repositories.ContainerRepository
	MicroVms() repositories.MicroVmRepository
	ContainerUidRanges() repositories.ContainerUidRangeRepository

	SaveChanges(ctx context.Context) error
}
