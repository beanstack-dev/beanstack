package volumedriver

import (
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

type Driver interface {
	Create(ctx context.Context, volume *repositories.Volume, pool *repositories.Pool) error
	Delete(ctx context.Context, volume *repositories.Volume, pool *repositories.Pool) error
}

func Get(dp *ioc.DependencyProvider, pool *repositories.Pool) (Driver, error) {
	switch pool.GetDriver() {
	case repositories.PoolDriverCeph:
		return &cephDriver{}, nil

	case repositories.PoolDriverLocal:
		return &localDriver{dp: dp}, nil

	default:
		return nil, fmt.Errorf("unknown pool driver: %s", pool.GetDriver())
	}
}
