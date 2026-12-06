package volumedriver

import (
	"beanstack/internal/controlplane/repositories"
	"context"
	"fmt"
)

type cephDriver struct{}

func (d *cephDriver) Create(_ context.Context, _ *repositories.Volume, _ *repositories.Pool) error {
	return fmt.Errorf("the ceph volume driver is not implemented yet")
}

func (d *cephDriver) Delete(_ context.Context, _ *repositories.Volume, _ *repositories.Pool) error {
	return fmt.Errorf("the ceph volume driver is not implemented yet")
}
