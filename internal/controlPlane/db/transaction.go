package db

import "beanstack/internal/controlPlane/repositories"

type Transaction interface {
	Nodes() repositories.NodeRepository
	Instances() repositories.InstanceRepository
	Commit() error
	Rollback() error
}
