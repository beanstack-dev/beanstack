package volumedriver

import (
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"
)

type localDriver struct {
}

func (d *localDriver) Create(ctx context.Context, volume *repositories.Volume, pool *repositories.Pool) error {
	return fmt.Errorf("the local volume driver needs the agent storage service, which is not implemented yet")
}

func (d *localDriver) Delete(ctx context.Context, volume *repositories.Volume, pool *repositories.Pool) error {
	return fmt.Errorf("the local volume driver needs the agent storage service, which is not implemented yet")
}
