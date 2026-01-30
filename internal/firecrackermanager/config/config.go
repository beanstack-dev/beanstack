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
	TerminalServerAgentApi       string
	MicroVmServerAgentApi        string
	SocketPath                   string
	TerminalServerExecutablePath string
	ConvertedOciImageDirectory   string
	MicroVmStorageDirectory      string
	KernelStorageDirectory       string
	JailerDirectory              string
}

var C Config

var k = koanf.New(".")

func Init() error {
	return confighelper.InitHelper(
		k,
		"BEANSTACK_FIRECRACKERMANAGER_",
		args.ConfigFilePath(),
		&C,
		setDefaults,
	)
}

func setDefaults() error {
	if C.TerminalServerAgentApi == "" {
		return fmt.Errorf("TerminalServerAgentApi must be set")
	}

	if C.MicroVmServerAgentApi == "" {
		return fmt.Errorf("MicroVmServerAgentApi must be set")
	}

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

	if C.TerminalServerExecutablePath == "" {
		return fmt.Errorf("TerminalServerExecutablePath must be set")
	}

	if C.ConvertedOciImageDirectory == "" {
		return fmt.Errorf("ConvertedOciImageDirectory must be set")
	}

	if C.MicroVmStorageDirectory == "" {
		return fmt.Errorf("MicroVmStorageDirectory must be set")
	}

	if C.KernelStorageDirectory == "" {
		return fmt.Errorf("KernelStorageDirectory must be set")
	}

	if C.JailerDirectory == "" {
		return fmt.Errorf("JailerDirectory must be set")
	}

	if args.IsDevelopment() {
		err := os.MkdirAll(C.MicroVmStorageDirectory, 0755)
		if err != nil {
			return fmt.Errorf("failed to create microvm storage directory: %w", err)
		}

		err = os.MkdirAll(C.JailerDirectory, 0755)
		if err != nil {
			return fmt.Errorf("failed to create jailer directory: %w", err)
		}
	}

	return nil
}
