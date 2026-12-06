package driver

import (
	"path"

	"github.com/The127/go-clock"

	"github.com/google/uuid"
	"github.com/gwenya/qemu-driver/execution"
	"github.com/gwenya/qemu-driver/systemd"
)

type Option interface {
	apply(*driver) error
	priority() int
}

type driverOption struct {
	fn   func(*driver) error
	prio int
}

func (o *driverOption) apply(d *driver) error {
	return o.fn(d)
}

func (o *driverOption) priority() int {
	return o.prio
}

func WithClock(clk clock.Service) Option {
	return &driverOption{
		fn: func(d *driver) error {
			d.clock = clk
			return nil
		},
	}
}

func WithSystemID(id uuid.UUID) Option {
	return &driverOption{
		fn: func(d *driver) error {
			d.systemID = id
			return nil
		},
		prio: 0,
	}
}

func WithStorageDirectory(dir string) Option {
	return &driverOption{
		fn: func(d *driver) error {
			d.storageDirectory = dir
			return nil
		},
		prio: 0,
	}
}

func WithRuntimeDirectory(dir string) Option {
	return &driverOption{
		fn: func(d *driver) error {
			d.runtimeDirectory = dir
			return nil
		},
		prio: 0,
	}
}

func WithCloudHypervisorPath(chPath string) Option {
	return &driverOption{
		fn: func(d *driver) error {
			d.cloudHypervisorPath = chPath
			return nil
		},
		prio: 0,
	}
}

func WithLogger(logger Logger) Option {
	return &driverOption{
		fn: func(d *driver) error {
			d.logger = logger
			return nil
		},
		prio: 0,
	}
}

type SystemdStrategyOptions struct {
	UnitNamePrefix string
	SELinuxContext string
}

func WithSystemdStrategy(opts SystemdStrategyOptions, sdWaiter systemd.Waiter) Option {
	return &driverOption{
		fn: func(d *driver) error {
			executionStrategy, err := execution.NewSystemdStrategy(execution.SystemdOptions{
				UnitNameFilePath: path.Join(d.runtimePath(unitNameFileName)),
				UnitNamePrefix:   opts.UnitNamePrefix,
				SELinuxContext:   opts.SELinuxContext,
				Logger:           d.logger,
				SystemdWaiter:    sdWaiter,
			})
			if err != nil {
				return err
			}

			d.executionStrategy = executionStrategy

			return nil
		},
		prio: 1,
	}
}
