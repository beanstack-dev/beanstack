package pooldriver

import (
	"beanstack/internal/controlplane/models"
	"context"
)

type localDriver struct{}

func (d *localDriver) Create(_ context.Context, _ *models.Pool) error {
	return nil
}

func (d *localDriver) Delete(_ context.Context, _ *models.Pool) error {
	return nil
}
