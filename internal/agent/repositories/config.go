package repositories

import (
	"beanstack/internal/utils/change"
	"context"
	"errors"
)

type ConfigChange int

const (
	ConfigControlplaneAddressChange ConfigChange = iota
	ConfigVxlanPortChange
	ConfigVxlanSourceAddressChange
)

type Config struct {
	Base
	change.List[ConfigChange]
	controlplaneAddress string
	vxlanPort           uint32
	vxlanSourceAddress  string
}

func NewConfig(
	controlplaneAddress string,
	vxlanPort uint32,
	vxlanSourceAddress string,
) *Config {
	return &Config{
		Base:                NewBase(),
		List:                change.NewChanges[ConfigChange](),
		controlplaneAddress: controlplaneAddress,
		vxlanPort:           vxlanPort,
		vxlanSourceAddress:  vxlanSourceAddress,
	}
}

func NewConfigFromDB(
	controlplaneAddress string,
	vxlanPort uint32,
	vxlanSourceAddress string,
	base Base,
) *Config {
	return &Config{
		Base:                base,
		List:                change.NewChanges[ConfigChange](),
		controlplaneAddress: controlplaneAddress,
		vxlanPort:           vxlanPort,
		vxlanSourceAddress:  vxlanSourceAddress,
	}
}

func (c *Config) GetControlplaneAddress() string {
	return c.controlplaneAddress
}

func (c *Config) SetControlplaneAddress(controlplaneAddress string) {
	if controlplaneAddress == c.controlplaneAddress {
		return
	}

	c.controlplaneAddress = controlplaneAddress
	c.TrackChange(ConfigControlplaneAddressChange)
}

func (c *Config) GetVxlanPort() uint32 {
	return c.vxlanPort
}

func (c *Config) SetVxlanPort(vxlanPort uint32) {
	if vxlanPort == c.vxlanPort {
		return
	}

	c.vxlanPort = vxlanPort
	c.TrackChange(ConfigVxlanPortChange)
}

func (c *Config) GetVxlanSourceAddress() string {
	return c.vxlanSourceAddress
}

func (c *Config) SetVxlanSourceAddress(vxlanSourceAddress string) {
	if vxlanSourceAddress == c.vxlanSourceAddress {
		return
	}

	c.vxlanSourceAddress = vxlanSourceAddress
	c.TrackChange(ConfigVxlanSourceAddressChange)
}

type ConfigFilter struct {
}

func NewConfigFilter() *ConfigFilter {
	return &ConfigFilter{}
}

func (f *ConfigFilter) clone() *ConfigFilter {
	clone := *f
	return &clone
}

var ErrConfigNotFound = errors.New("config not found")

type ConfigRepository interface {
	Any(ctx context.Context, filter *ConfigFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *ConfigFilter) (*Config, error)
	First(ctx context.Context, filter *ConfigFilter) (*Config, error)
	Insert(cluster *Config)
	Update(cluster *Config)
}
