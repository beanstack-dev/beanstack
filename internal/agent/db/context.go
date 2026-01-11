package db

import (
	"beanstack/internal/agent/repositories"
	"context"
)

const (
	ClusterType = iota
	InstanceType
	NetworkType
	NetworkAdapterType
	VolumeType
	ContainerType
)

type Context interface {
	Cluster() repositories.ClusterRepository
	Instances() repositories.InstanceRepository
	Networks() repositories.NetworkRepository
	NetworkAdapters() repositories.NetworkAdapterRepository
	Volumes() repositories.VolumeRepository
	Containers() repositories.ContainerRepository

	SaveChanges(ctx context.Context) error
}
