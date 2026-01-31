package config

import (
	"beanstack/internal/firecrackermanager/args"
	"beanstack/internal/shared/confighelper"
	"beanstack/internal/utils/files"
	"fmt"
	"os"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	SocketPath       string
	StorageDirectory string
}

var C Config

var k = koanf.New(".")

func Init() error {
	return confighelper.InitHelper(
		k,
		"BEANSTACK_IMAGEMANAGER_",
		args.ConfigFilePath(),
		&C,
		setDefaults,
	)
}

func setDefaults() error {
	if C.SocketPath == "" {
		return fmt.Errorf("SocketPath must be set")
	}

	exists, err := files.Exists(C.SocketPath)
	if err != nil {
		return fmt.Errorf("checking socket path: %w", err)
	}

	if exists {
		return fmt.Errorf("socket path %s exists already", C.SocketPath)
	}

	if C.StorageDirectory == "" {
		return fmt.Errorf("StorageDirectory must be set")
	}

	if args.IsDevelopment() {
		err := os.MkdirAll(C.StorageDirectory, 0755)
		if err != nil {
			return fmt.Errorf("failed to create storage directory: %w", err)
		}
	}

	return nil
}
