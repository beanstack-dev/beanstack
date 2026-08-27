package db

import (
	"beanstack/internal/agent/repositories"
	"context"
)

const (
	VmType = iota
	NetworkType
	NetworkAdapterType
	ContainerType
	MicroVmType
	ContainerUidRangeType
)

type Context interface {
	Vms() repositories.VmRepository
	Networks() repositories.NetworkRepository
	NetworkAdapters() repositories.NetworkAdapterRepository
	Containers() repositories.ContainerRepository
	MicroVms() repositories.MicroVmRepository
	ContainerUidRanges() repositories.ContainerUidRangeRepository

	SaveChanges(ctx context.Context) error
}
