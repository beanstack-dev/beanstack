package volumedriver

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/shared/tlsConfig"
	"context"
	"fmt"
)

type Driver interface {
	Create(ctx context.Context, volume *models.Volume, pool *models.Pool) error
	Delete(ctx context.Context, volume *models.Volume, pool *models.Pool) error
}

func Get(dbFactory db.Factory, tlsConfigProvider tlsConfig.Provider, pool *models.Pool) (Driver, error) {
	switch pool.GetDriver() {
	case models.PoolDriverCeph:
		return &cephDriver{}, nil

	case models.PoolDriverLocal:
		return &localDriver{dbFactory: dbFactory, tlsConfigProvider: tlsConfigProvider}, nil

	default:
		return nil, fmt.Errorf("unknown pool driver: %s", pool.GetDriver())
	}
}
