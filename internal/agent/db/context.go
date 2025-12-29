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
)

type Context interface {
	Cluster() repositories.ClusterRepository
	Instances() repositories.InstanceRepository
	Networks() repositories.NetworkRepository
	NetworkAdapters() repositories.NetworkAdapterRepository

	SaveChanges(ctx context.Context) error
}
