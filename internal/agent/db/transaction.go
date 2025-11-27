package db

import "beanstack/internal/agent/repositories"

type Transaction interface {
	Instances() repositories.InstanceRepository
	Commit() error
	Rollback() error
}
