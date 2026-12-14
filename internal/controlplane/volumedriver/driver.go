package volumedriver

import (
	"beanstack/internal/controlplane/models"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

type Driver interface {
	Create(ctx context.Context, volume *models.Volume, pool *models.Pool) error
	Delete(ctx context.Context, volume *models.Volume, pool *models.Pool) error
}

func Get(dp *ioc.DependencyProvider, pool *models.Pool) (Driver, error) {
	switch pool.GetDriver() {
	case models.PoolDriverCeph:
		return &cephDriver{}, nil

	case models.PoolDriverLocal:
		return &localDriver{dp: dp}, nil

	default:
		return nil, fmt.Errorf("unknown pool driver: %s", pool.GetDriver())
	}
}
