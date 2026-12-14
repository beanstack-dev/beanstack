package pooldriver

import (
	"beanstack/internal/controlplane/models"
	"context"
	"fmt"
)

type Driver interface {
	Create(ctx context.Context, pool *models.Pool) error
	Delete(ctx context.Context, pool *models.Pool) error
}

func Get(pool *models.Pool, cephConfigPath string) (Driver, error) {
	switch pool.GetDriver() {
	case models.PoolDriverCeph:
		return &cephDriver{configPath: cephConfigPath}, nil

	case models.PoolDriverLocal:
		return &localDriver{}, nil

	default:
		return nil, fmt.Errorf("unknown pool driver: %s", pool.GetDriver())
	}
}
