package config

import (
	"beanstack/internal/microvmmanager/args"
	"beanstack/internal/shared/confighelper"
	"beanstack/internal/utils/files"
	"fmt"

	"github.com/knadh/koanf/v2"
)

type Config struct {
	TerminalServerAgentAPI       string
	MicroVMServerAgentAPI        string
	TerminalServerExecutablePath string
	CloudHypervisorPath          string
	GuestInitramfsPath           string
	SocketPath                   string
	InstanceStorageDirectory     string
	InstanceRuntimeDirectory     string
	HealthSocketPath             string
}

var C Config

var k = koanf.New(".")

func Init() error {
	return confighelper.InitHelper(
		k,
		"BEANSTACK_MICROVMMANAGER_",
		args.ConfigFilePath(),
		&C,
		setDefaults,
	)
}

func setDefaults() error {
	if C.CloudHypervisorPath == "" {
		return fmt.Errorf("CloudHypervisorPath must be set")
	}

	if C.GuestInitramfsPath == "" {
		return fmt.Errorf("GuestInitramfsPath must be set")
	}

	if C.InstanceStorageDirectory == "" {
		return fmt.Errorf("InstanceStorageDirectory must be set")
	}

	if C.InstanceRuntimeDirectory == "" {
		return fmt.Errorf("InstanceRuntimeDirectory must be set")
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

	if C.TerminalServerAgentAPI == "" {
		return fmt.Errorf("TerminalServerAgentApi must be set")
	}

	if C.MicroVMServerAgentAPI == "" {
		return fmt.Errorf("MicroVmServerAgentApi must be set")
	}

	if C.HealthSocketPath == "" {
		return fmt.Errorf("HealthSocketPath must be set")
	}

	return nil
}
