package pooldriver

import (
	"beanstack/internal/controlplane/repositories"
	"context"
)

type localDriver struct {
}

func (d *localDriver) Create(ctx context.Context, pool *repositories.Pool) error {
	return nil
}

func (d *localDriver) Delete(ctx context.Context, pool *repositories.Pool) error {
	return nil
}
