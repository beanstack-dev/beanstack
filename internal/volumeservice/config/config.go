package config

import (
	"beanstack/internal/shared/confighelper"
	"beanstack/internal/volumeservice/args"
	"fmt"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	SocketPath             string
	VolumeStorageDirectory string
	HealthSocketPath       string
}

var C Config

var k = koanf.New(".")

func Init() error {
	return confighelper.InitHelper(
		k,
		"BEANSTACK_VOLUMESERVICE_",
		args.ConfigFilePath(),
		&C,
		setDefaults,
	)
}

func setDefaults() error {
	if C.SocketPath == "" {
		return fmt.Errorf("SocketPath must be set")
	}

	if C.VolumeStorageDirectory == "" {
		return fmt.Errorf("VolumeStorageDirectory must be set")
	}

	if C.HealthSocketPath == "" {
		return fmt.Errorf("HealthSocketPath must be set")
	}

	return nil
}
