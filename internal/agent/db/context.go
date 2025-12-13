package db

import (
	"beanstack/internal/agent/repositories"
	"context"
)

type Context interface {
	Cluster() repositories.ClusterRepository
	Instances() repositories.InstanceRepository

	SaveChanges(ctx context.Context) error
}
