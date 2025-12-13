package db

import (
	"beanstack/internal/agent/repositories"
	"context"
)

type DbContext interface {
	Cluster() repositories.ClusterRepository
	Instances() repositories.InstanceRepository

	Commit(ctx context.Context) error
	Rollback() error
}
