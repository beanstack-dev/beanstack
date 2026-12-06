package manager

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

type VolumeDriverOptions interface {
	isVolumeDriverOptions()
}

type LocalVolumeDriverOptions struct{}

func (LocalVolumeDriverOptions) isVolumeDriverOptions() {}

type Driver interface {
	Realize(ctx context.Context, poolID uuid.UUID, volumeID uuid.UUID) (string, error)
	Release(ctx context.Context, poolID uuid.UUID, volumeID uuid.UUID) error
}

type Manager interface {
	RealizeVolume(ctx context.Context, poolID uuid.UUID, volumeID uuid.UUID, options VolumeDriverOptions) (string, error)
	ReleaseVolume(ctx context.Context, poolID uuid.UUID, volumeID uuid.UUID, options VolumeDriverOptions) error
}

type manager struct {
	volumeServiceAPI string
}

func New(volumeServiceAPI string) Manager {
	return &manager{
		volumeServiceAPI: volumeServiceAPI,
	}
}

func (m *manager) getDriver(options VolumeDriverOptions) (Driver, error) {
	switch options.(type) {
	case LocalVolumeDriverOptions:
		return &localDriver{
			volumeServiceAPI: m.volumeServiceAPI,
		}, nil

	default:
		return nil, fmt.Errorf("unknown volume driver options: %T", options)
	}
}

func (m *manager) RealizeVolume(ctx context.Context, poolID uuid.UUID, volumeID uuid.UUID, options VolumeDriverOptions) (string, error) {
	driver, err := m.getDriver(options)
	if err != nil {
		return "", err
	}

	return driver.Realize(ctx, poolID, volumeID)
}

func (m *manager) ReleaseVolume(ctx context.Context, poolID uuid.UUID, volumeID uuid.UUID, options VolumeDriverOptions) error {
	driver, err := m.getDriver(options)
	if err != nil {
		return err
	}

	return driver.Release(ctx, poolID, volumeID)
}
