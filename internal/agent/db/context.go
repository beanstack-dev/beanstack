package db

import (
	"beanstack/internal/agent/repositories"
	"context"
)

const (
	VMType = iota
	NetworkType
	NetworkAdapterType
	ContainerType
	MicroVMType
	ContainerUIDRangeType
)

type Context interface {
	Vms() repositories.VMRepository
	Networks() repositories.NetworkRepository
	NetworkAdapters() repositories.NetworkAdapterRepository
	Containers() repositories.ContainerRepository
	MicroVms() repositories.MicroVMRepository
	ContainerUIDRanges() repositories.ContainerUIDRangeRepository

	SaveChanges(ctx context.Context) error
}
