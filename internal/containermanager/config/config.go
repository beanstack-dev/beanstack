package config

import (
	"beanstack/internal/containermanager/args"
	"beanstack/internal/shared/confighelper"
	"beanstack/internal/utils/files"
	"fmt"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	ContainerServerAgentApi      string
	OciRuntimeExecutable         string
	SocketPath                   string
	OciContainerStorageDirectory string
	OciRuntimeStorageDirectory   string
	TerminalServerExecutablePath string
	TerminalServerAgentApi       string
	DhcpClientExecutablePath     string
	HealthSocketPath             string
}

var C Config

var k = koanf.New(".")

func Init() error {
	return confighelper.InitHelper(
		k,
		"BEANSTACK_CONTAINERMANAGER_",
		args.ConfigFilePath(),
		&C,
		setDefaults,
	)
}

func setDefaults() error {
	if C.OciRuntimeExecutable == "" {
		return fmt.Errorf("OciRuntimeExecutable must be set")
	}

	if C.SocketPath == "" {
		return fmt.Errorf("SocketPath must be set")
	}

	if C.OciRuntimeStorageDirectory == "" {
		return fmt.Errorf("OciRuntimeStorageDirectory must be set")
	}

	exists, err := files.Exists(C.SocketPath)
	if err != nil {
		return fmt.Errorf("checking socket path: %w", err)
	}

	if exists {
		return fmt.Errorf("socket path %s exists already", C.SocketPath)
	}

	if C.ContainerServerAgentApi == "" {
		return fmt.Errorf("ContainerServerAgentApi must be set")
	}

	if C.OciContainerStorageDirectory == "" {
		return fmt.Errorf("OciContainerStorageDirectory must be set")
	}

	if C.TerminalServerExecutablePath == "" {
		return fmt.Errorf("TerminalServerExecutablePath must be set")
	}

	if C.TerminalServerAgentApi == "" {
		return fmt.Errorf("TerminalServerAgentApi must be set")
	}

	if C.DhcpClientExecutablePath == "" {
		return fmt.Errorf("DhcpClientExecutablePath must be set")
	}

	if C.HealthSocketPath == "" {
		return fmt.Errorf("HealthSocketPath must be set")
	}

	return nil
}
