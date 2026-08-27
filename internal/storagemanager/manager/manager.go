package manager

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

type VolumeDriverOptions interface {
	isVolumeDriverOptions()
}

type LocalVolumeDriverOptions struct {
}

func (LocalVolumeDriverOptions) isVolumeDriverOptions() {}

type Driver interface {
	Realize(ctx context.Context, poolId uuid.UUID, volumeId uuid.UUID) (string, error)
	Release(ctx context.Context, poolId uuid.UUID, volumeId uuid.UUID) error
}

type Manager interface {
	RealizeVolume(ctx context.Context, poolId uuid.UUID, volumeId uuid.UUID, options VolumeDriverOptions) (string, error)
	ReleaseVolume(ctx context.Context, poolId uuid.UUID, volumeId uuid.UUID, options VolumeDriverOptions) error
}

type manager struct {
	volumeServiceApi string
}

func New(volumeServiceApi string) Manager {
	return &manager{
		volumeServiceApi: volumeServiceApi,
	}
}

func (m *manager) getDriver(options VolumeDriverOptions) (Driver, error) {
	switch options.(type) {
	case LocalVolumeDriverOptions:
		return &localDriver{
			volumeServiceApi: m.volumeServiceApi,
		}, nil

	default:
		return nil, fmt.Errorf("unknown volume driver options: %T", options)
	}
}

func (m *manager) RealizeVolume(ctx context.Context, poolId uuid.UUID, volumeId uuid.UUID, options VolumeDriverOptions) (string, error) {
	driver, err := m.getDriver(options)
	if err != nil {
		return "", err
	}

	return driver.Realize(ctx, poolId, volumeId)
}

func (m *manager) ReleaseVolume(ctx context.Context, poolId uuid.UUID, volumeId uuid.UUID, options VolumeDriverOptions) error {
	driver, err := m.getDriver(options)
	if err != nil {
		return err
	}

	return driver.Release(ctx, poolId, volumeId)
}
