package pooldriver

import (
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"
)

type Driver interface {
	Create(ctx context.Context, pool *repositories.Pool) error
	Delete(ctx context.Context, pool *repositories.Pool) error
}

func Get(pool *repositories.Pool, cephConfigPath string) (Driver, error) {
	switch pool.GetDriver() {
	case repositories.PoolDriverCeph:
		return &cephDriver{configPath: cephConfigPath}, nil

	case repositories.PoolDriverLocal:
		return &localDriver{}, nil

	default:
		return nil, fmt.Errorf("unknown pool driver: %s", pool.GetDriver())
	}
}
