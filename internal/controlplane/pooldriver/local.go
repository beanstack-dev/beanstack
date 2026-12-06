package pooldriver

import (
	"beanstack/internal/controlplane/repositories"
	"context"
)

type localDriver struct{}

func (d *localDriver) Create(_ context.Context, _ *repositories.Pool) error {
	return nil
}

func (d *localDriver) Delete(_ context.Context, _ *repositories.Pool) error {
	return nil
}
