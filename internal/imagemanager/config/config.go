package config

import (
	"beanstack/internal/imagemanager/args"
	"beanstack/internal/shared/confighelper"
	"beanstack/internal/utils/files"
	"fmt"
	"os"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	SocketPath             string
	OciStorageDirectory    string
	KernelStorageDirectory string
	RootFsStorageDirectory string
	Qcow2StorageDirectory  string
	HealthSocketPath       string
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

	if C.KernelStorageDirectory == "" {
		return fmt.Errorf("KernelStorageDirectory must be set")
	}

	if C.OciStorageDirectory == "" {
		return fmt.Errorf("OciStorageDirectory must be set")
	}

	if C.RootFsStorageDirectory == "" {
		return fmt.Errorf("RootFsStorageDirectory must be set")
	}

	if C.Qcow2StorageDirectory == "" {
		return fmt.Errorf("Qcow2StorageDirectory must be set")
	}

	if args.IsDevelopment() {
		err := os.MkdirAll(C.OciStorageDirectory, 0755)
		if err != nil {
			return fmt.Errorf("failed to create storage directory: %w", err)
		}

		err = os.MkdirAll(C.KernelStorageDirectory, 0755)
		if err != nil {
			return fmt.Errorf("failed to create kernel storage directory: %w", err)
		}

		err = os.MkdirAll(C.RootFsStorageDirectory, 0755)
		if err != nil {
			return fmt.Errorf("failed to create rootfs storage directory: %w", err)
		}

		err = os.MkdirAll(C.Qcow2StorageDirectory, 0755)
		if err != nil {
			return fmt.Errorf("failed to create qcow2 storage directory: %w", err)
		}
	}

	if C.HealthSocketPath == "" {
		return fmt.Errorf("HealthSocketPath must be set")
	}

	return nil
}
