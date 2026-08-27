package volumedriver

import (
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"
)

type cephDriver struct {
}

func (d *cephDriver) Create(ctx context.Context, volume *repositories.Volume, pool *repositories.Pool) error {
	return fmt.Errorf("the ceph volume driver is not implemented yet")
}

func (d *cephDriver) Delete(ctx context.Context, volume *repositories.Volume, pool *repositories.Pool) error {
	return fmt.Errorf("the ceph volume driver is not implemented yet")
}
