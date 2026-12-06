package config

import (
	"beanstack/internal/shared/confighelper"
	"beanstack/internal/storagemanager/args"
	"fmt"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	SocketPath       string
	VolumeServiceAPI string
	HealthSocketPath string
}

var C Config

var k = koanf.New(".")

func Init() error {
	return confighelper.InitHelper(
		k,
		"BEANSTACK_STORAGEMANAGER_",
		args.ConfigFilePath(),
		&C,
		setDefaults,
	)
}

func setDefaults() error {
	if C.SocketPath == "" {
		return fmt.Errorf("SocketPath must be set")
	}

	if C.VolumeServiceAPI == "" {
		return fmt.Errorf("VolumeServiceApi must be set")
	}

	if C.HealthSocketPath == "" {
		return fmt.Errorf("HealthSocketPath must be set")
	}

	return nil
}
