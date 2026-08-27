package volumedriver

import (
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"
)

type Driver interface {
	Create(ctx context.Context, volume *repositories.Volume, pool *repositories.Pool) error
	Delete(ctx context.Context, volume *repositories.Volume, pool *repositories.Pool) error
}

func Get(pool *repositories.Pool) (Driver, error) {
	switch pool.GetDriver() {
	case repositories.PoolDriverCeph:
		return &cephDriver{}, nil

	case repositories.PoolDriverLocal:
		return &localDriver{}, nil

	default:
		return nil, fmt.Errorf("unknown pool driver: %s", pool.GetDriver())
	}
}
